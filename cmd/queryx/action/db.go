package action

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"ariga.io/atlas/sql/migrate"
	"ariga.io/atlas/sql/mysql"
	"ariga.io/atlas/sql/postgres"
	sqlschema "ariga.io/atlas/sql/schema"
	"ariga.io/atlas/sql/sqlite"
	"github.com/spf13/cobra"
	"github.com/swiftcarrot/queryx/adapter"
	"github.com/swiftcarrot/queryx/schema"
)

func newAdapter() (adapter.Adapter, error) {
	sch, err := newSchema()
	if err != nil {
		return nil, err
	}

	environment := os.Getenv("QUERYX_ENV")
	if environment == "" {
		environment = "development"
	}

	return adapter.NewAdapter(sch.Databases[0].LoadConfig(environment))
}

func findSchemaChanges(
	a string,
	db adapter.Adapter,
	database *schema.Database,
) ([]*migrate.Change, error) {
	ctx := context.Background()

	var driver migrate.Driver
	var err error
	var from *sqlschema.Schema
	var desired *sqlschema.Schema

	environment := os.Getenv("QUERYX_ENV")
	if environment == "" {
		environment = "development"
	}
	config := database.LoadConfig(environment)
	dbName := adapter.NewConfig(config).Database

	if a == "postgresql" {
		driver, err = postgres.Open(db)
		if err != nil {
			return nil, err
		}
		from, err = driver.InspectSchema(ctx, "public", &sqlschema.InspectOptions{
			Tables: database.Tables(),
		})
		if err != nil {
			return nil, err
		}
		desired = database.CreatePostgreSQLSchema(dbName)
	} else if a == "mysql" {
		driver, err = mysql.Open(db)
		if err != nil {
			return nil, err
		}
		from, err = driver.InspectSchema(ctx, dbName, &sqlschema.InspectOptions{
			Tables: database.Tables(),
		})
		if err != nil {
			return nil, err
		}
		desired = database.CreateMySQLSchema(dbName)
	} else if a == "sqlite" {
		driver, err = sqlite.Open(db)
		if err != nil {
			return nil, err
		}
		from, err = driver.InspectSchema(ctx, "", &sqlschema.InspectOptions{
			Tables: database.Tables(),
		})
		if err != nil {
			return nil, err
		}
		desired = database.CreateSQLiteSchema("")
	}

	changes, err := driver.SchemaDiff(from, desired)
	if err != nil {
		return nil, err
	}

	filteredChanges := make([]sqlschema.Change, 0, len(changes))
	for _, c := range changes {
		switch c.(type) {
		case *sqlschema.AddForeignKey, *sqlschema.DropForeignKey, *sqlschema.ModifyForeignKey:
			continue
		case *sqlschema.AddCheck, *sqlschema.DropCheck:
			continue
		}
		filteredChanges = append(filteredChanges, c)
	}
	changes = filteredChanges

	for _, c := range changes {
		if d, ok := c.(*sqlschema.DropTable); ok {
			d.Extra = append(d.Extra, &sqlschema.IfExists{})
		}
		if c, ok := c.(*sqlschema.AddTable); ok {
			c.Extra = append(c.Extra, &sqlschema.IfNotExists{})
		}
	}

	plan, err := driver.PlanChanges(ctx, "plan", changes)
	if err != nil {
		return nil, err
	}

	// workaround for ariga/atlas sqlite driver: it appends "IF [NOT] EXISTS"
	// after the table name (e.g. "CREATE TABLE `t` IF NOT EXISTS"), which
	// SQLite rejects; mysql/postgres drivers emit the correct order.
	for _, c := range plan.Changes {
		c.Cmd = fixIfExistsOrder(c.Cmd)
		if rev, ok := c.Reverse.(string); ok {
			c.Reverse = fixIfExistsOrder(rev)
		}
	}

	return plan.Changes, nil
}

var (
	createTableIfExistsRe = regexp.MustCompile("^(CREATE TABLE) (\\S+) (IF NOT EXISTS)")
	dropTableIfExistsRe   = regexp.MustCompile("^(DROP TABLE) (\\S+) (IF EXISTS)")
)

func fixIfExistsOrder(s string) string {
	s = createTableIfExistsRe.ReplaceAllString(s, "$1 $3 $2")
	s = dropTableIfExistsRe.ReplaceAllString(s, "$1 $3 $2")
	return s
}

var dbCreateCmd = &cobra.Command{
	Use:   "db:create",
	Short: "Creates database",
	RunE: func(cmd *cobra.Command, args []string) error {
		adapter, err := newAdapter()
		if err != nil {
			return err
		}
		return adapter.CreateDatabase()
	},
}

var dbDropCmd = &cobra.Command{
	Use:   "db:drop",
	Short: "Drops database",
	RunE: func(cmd *cobra.Command, args []string) error {
		adapter, err := newAdapter()
		if err != nil {
			return err
		}
		return adapter.DropDatabase()
	},
}

var dbMigrateCmd = &cobra.Command{
	Use:   "db:migrate",
	Short: "Migrates database according to schema",
	// TODO: support --version
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := newAdapter()
		if err != nil {
			return err
		}
		if err := a.Open(); err != nil {
			return err
		}
		// defer a.Close()

		migrator, err := adapter.NewMigrator(a)
		if err != nil {
			return err
		}
		if err := migrator.Up(); err != nil {
			return err
		}
		return nil
		// if err := dbMigrateGenerate(); err != nil {
		// 	return err
		// }
		// if err := migrator.FindMigrations(); err != nil {
		// 	return err
		// }
		// return migrator.Up()
	},
}

func createFile(f string, content string) error {
	// TODO: add logger
	// TODO: mkdirp
	fmt.Println("Created", f)
	if err := os.WriteFile(f, []byte(content), 0644); err != nil {
		return err
	}

	return nil
}

func dbMigrateGenerate() error {
	sch, err := newSchema()
	if err != nil {
		return err
	}

	adapter, err := newAdapter()
	if err != nil {
		return err
	}

	if err = adapter.Open(); err != nil {
		return err
	}
	// defer adapter.Close()

	database := sch.Databases[0]
	changes, err := findSchemaChanges(sch.Databases[0].Adapter, adapter, database)
	if err != nil {
		return err
	}

	if len(changes) == 0 {
		fmt.Println("No schema changes found.")
		return nil
	}

	ups := []string{}
	downs := []string{}
	for _, change := range changes {
		if change.Cmd != "" {
			ups = append(ups, change.Cmd+";")
		}

		stmts, err := change.ReverseStmts()
		if err != nil {
			return err
		}
		downs = append(stmts, downs...)
	}
	// TODO: support windows line break
	up := strings.Join(ups, "\n")
	down := strings.Join(downs, ";\n")

	// TODO: support migration name
	name := "auto"

	// TODO: should prompt in name conflict, support overwrite/skip flag like rails g
	var version string
	// for _, m := range migrator.UpMigrations {
	// 	if m.Name == name {
	// 		version = m.Version
	// 	}
	// }

	if version == "" {
		version = time.Now().Format("20060102150405")
	}

	upFile := filepath.Join(database.Name, "migrations", fmt.Sprintf("%s_%s.up.sql", version, name))
	downFile := filepath.Join(
		database.Name,
		"migrations",
		fmt.Sprintf("%s_%s.down.sql", version, name),
	)

	if err := createFile(upFile, up); err != nil {
		return err
	}
	if err := createFile(downFile, down); err != nil {
		return err
	}
	return nil
}

var dbMigrateGenerateCmd = &cobra.Command{
	Use:   "db:migrate:generate",
	Short: "Generate versioned migration file according to schema",
	RunE: func(cmd *cobra.Command, args []string) error {
		return dbMigrateGenerate()
	},
}

var dbRollbackCmd = &cobra.Command{
	Use:   "db:rollback",
	Short: "Rollback last migration",
	// TODO: add --step
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := newAdapter()
		if err != nil {
			return err
		}
		if err := a.Open(); err != nil {
			return err
		}
		migrator, err := adapter.NewMigrator(a)
		if err != nil {
			return err
		}
		if err := migrator.Down(); err != nil {
			return err
		}
		return nil
	},
}

var dbMigrateStatusCmd = &cobra.Command{
	Use:   "db:migrate:status",
	Short: "List current migration status",
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := newAdapter()
		if err != nil {
			return err
		}
		if err := a.Open(); err != nil {
			return err
		}
		migrator, err := adapter.NewMigrator(a)
		if err != nil {
			return err
		}
		if versions, err := migrator.Status(); err != nil {
			return err
		} else {
			for _, version := range versions {
				fmt.Println(version)
			}
		}
		return nil
	},
}

var dbVersionCmd = &cobra.Command{
	Use:   "db:version",
	Short: "Prints current migration version",
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := newAdapter()
		if err != nil {
			return err
		}
		if err := a.Open(); err != nil {
			return err
		}
		migrator, err := adapter.NewMigrator(a)
		if err != nil {
			return err
		}
		if version, err := migrator.Version(); err != nil {
			return err
		} else {
			fmt.Println(version)
		}
		return nil
	},
}
