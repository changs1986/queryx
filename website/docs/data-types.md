# Data Types

::: warning
The following document is a work in progress.
:::

Predefined data types in queryx:

- `integer`:
- `bigint`:
- `string`:
- `text`:
- `boolean`: A true/false value
- `float`:
- `json/jsonb`:
- `uuid`:
- `datetime`: A time and date (2006-01-02 15:04:05)
- `timestamp`: An absolute point in time, generated as Go `time.Time` (PostgreSQL `timestamptz`, MySQL `timestamp(6)`); when the column is nullable the model field is `queryx.Datetime`
- `time`: A time without date (2006-01-02)
- `date`: A date without time (15:04:05)
