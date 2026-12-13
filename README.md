# dutil

Google Cloud Firestore datastore mode unofficial CLI client and utilities. (dutil is named from `Datastore UTILity`.)

## Limitation

Support for datastore mode only. (Patches welcome)

## Examples

```prompt
$ dutil io lookup -p my-project1 'KEY(MyKind, "foo")' | dutil convert table
$ dutil io gql -p my-project1  'SELECT * FROM MyKind WHERE prop > 2'
$ dutil io query MyKind -p my-project1 --ancestor 'KEY(MyParentKind, "foo")' > dump.jsonl
$ dutil io upsert -p my-project2 < dump.jsonl
$ dutil io query MyKind -p my-project1 --filter 'prop > 2' --keys-only --format=encoded | xargs dutil io delete -p my-project1
```

## Install

Pre-built binaries are available on: https://github.com/karupanerura/dutil/releases/tag/v0.4.0

```prompt
$ VERSION=0.4.0
$ curl -sfLO https://github.com/karupanerura/dutil/releases/download/v${VERSION}/dutil_${VERSION}_$(go env GOOS)_$(go env GOARCH).tar.gz
$ tar zxf dutil_${VERSION}_$(go env GOOS)_$(go env GOARCH).tar.gz
$ install -m 0755 dutil $PREFIX
$ rm dutil dutil_${VERSION}_$(go env GOOS)_$(go env GOARCH).tar.gz
```

## Usage

### dutil io

I/O utilities.

```
Usage: dutil io <command>

Flags:
  -h, --help       Show context-sensitive help.
      --version    Show version

Commands:
  io lookup --projectId=STRING <keys> ...

  io query --projectId=STRING <kind>

  io insert --projectId=STRING

  io update --projectId=STRING

  io upsert --projectId=STRING

  io delete --projectId=STRING <keys> ...

  io gql --projectId=STRING <query>
```

#### dutil io lookup

```
Usage: dutil io lookup --projectId=STRING <keys> ...

Arguments:
  <keys> ...    Keys to lookup (format:
                https://support.google.com/cloud/answer/6361641)

Flags:
  -h, --help                    Show context-sensitive help.
      --version                 Show version

  -p, --projectId=STRING        Google Cloud Project ID ($DATASTORE_PROJECT_ID)
  -d, --databaseId=STRING       Cloud Datastore database ID
  -n, --namespace=STRING        Cloud Datastore namespace
      --emulator-host=STRING    Cloud Datastore emulator host
                                ($DATASTORE_EMULATOR_HOST)
      --with-metadata           Lookup with internal metadata in datastore
                                (EXPERIMENTAL)
```

Lookup results are written as JSON Lines. The command emits exactly one output
record for each input key, preserving the input order. If an entity is missing,
its corresponding record is `null`; missing entities alone do not cause the
command to fail.

For example:

```prompt
$ dutil io lookup -p my-project \
  'KEY(MyKind, "exists")' \
  'KEY(MyKind, "missing")'
{"key":{"kind":"MyKind","name":"exists"}}
null
```

NOTE: `--with-metadata` is an experimental feature to lookup with datastore internal metadata.
To simplify implementation, it separates API calls for each key.

#### dutil io query

```
Usage: dutil io query --projectId=STRING <kind>

Arguments:
  <kind>    Entity kind

Flags:
  -h, --help                    Show context-sensitive help.
      --version                 Show version

  -p, --projectId=STRING        Google Cloud Project ID ($DATASTORE_PROJECT_ID)
  -d, --databaseId=STRING       Cloud Datastore database ID
  -n, --namespace=STRING        Cloud Datastore namespace
      --emulator-host=STRING    Cloud Datastore emulator host
                                ($DATASTORE_EMULATOR_HOST)
      --key-format="json"       Key format to output for keys only query

Query
  --keys-only                    Return only keys of entities
  --ancestor=STRING              Ancestor key to query (format:
                                 https://support.google.com/cloud/answer/6361641)
  --distinct
  --distinctOn=DISTINCTON,...
  --project=PROJECT,...
  --filter=STRING                Entity filter query (format:
                                 GQL compound-condition
                                 https://cloud.google.com/datastore/docs/reference/gql_reference)
  --order=ORDER,...              Comma separated property names with optional
                                 '-' prefix for descending order
  --limit=INT                    Limit number of entities to query
  --offset=INT                   Offset number of entities to query
  --explain                      Explain query execution plan

Aggregation
  --count=COUNT            Count entities using aggregation query, the value
                           is alias name of the count result. (e.g. --count= or
                           --count=myAlias)
  --sum=FIELD-AND-ALIAS    Sum entities field using aggregation query, the value
                           is a target field name and optional alias name. (e.g.
                           --sum=myField or --sum=myField=myAlias)
  --avg=FIELD-AND-ALIAS    Average entities field using aggregation query, the
                           value is a target field name and optional alias name.
                           (e.g. --sum=myField or --sum=myField=myAlias)
```

#### dutil io gql

```
Usage: dutil io gql --projectId=STRING <query>

Arguments:
  <query>    GQL Query

Flags:
  -h, --help                    Show context-sensitive help.
  -p, --projectId=STRING        Google Cloud Project ID ($DATASTORE_PROJECT_ID)
  -d, --databaseId=STRING       Cloud Datastore database ID
  -n, --namespace=STRING        Cloud Datastore namespace
      --emulator-host=STRING    Cloud Datastore emulator host ($DATASTORE_EMULATOR_HOST)
```

#### dutil io insert

```
Usage: dutil io insert --projectId=STRING

Flags:
  -h, --help                    Show context-sensitive help.
      --version                 Show version

  -p, --projectId=STRING        Google Cloud Project ID ($DATASTORE_PROJECT_ID)
  -d, --databaseId=STRING       Cloud Datastore database ID
  -n, --namespace=STRING        Cloud Datastore namespace
      --emulator-host=STRING    Cloud Datastore emulator host
                                ($DATASTORE_EMULATOR_HOST)
  -f, --force                   Force insert without confirmation
                                ($DATASTORE_CLI_FORCE_INSERT)
  -c, --commit                  Commit transaction without confirmation
  -s, --silent                  Silent mode
```

#### dutil io update

```
Usage: dutil io update --projectId=STRING

Flags:
  -h, --help                    Show context-sensitive help.
      --version                 Show version

  -p, --projectId=STRING        Google Cloud Project ID ($DATASTORE_PROJECT_ID)
  -d, --databaseId=STRING       Cloud Datastore database ID
  -n, --namespace=STRING        Cloud Datastore namespace
      --emulator-host=STRING    Cloud Datastore emulator host
                                ($DATASTORE_EMULATOR_HOST)
  -f, --force                   Force update without confirmation
                                ($DATASTORE_CLI_FORCE_UPDATE)
  -c, --commit                  Commit transaction without confirmation
  -s, --silent                  Silent mode
```

#### dutil io upsert

```
Usage: dutil io upsert --projectId=STRING

Flags:
  -h, --help                    Show context-sensitive help.
      --version                 Show version

  -p, --projectId=STRING        Google Cloud Project ID ($DATASTORE_PROJECT_ID)
  -d, --databaseId=STRING       Cloud Datastore database ID
  -n, --namespace=STRING        Cloud Datastore namespace
      --emulator-host=STRING    Cloud Datastore emulator host
                                ($DATASTORE_EMULATOR_HOST)
  -f, --force                   Force upsert without confirmation
                                ($DATASTORE_CLI_FORCE_UPSERT)
  -c, --commit                  Commit transaction without confirmation
  -s, --silent                  Silent mode
```

#### dutil io delete

```
Usage: dutil io delete --projectId=STRING <keys> ...

Arguments:
  <keys> ...    Keys to delete (format:
                https://support.google.com/cloud/answer/6361641)

Flags:
  -h, --help                    Show context-sensitive help.
      --version                 Show version

  -p, --projectId=STRING        Google Cloud Project ID ($DATASTORE_PROJECT_ID)
  -d, --databaseId=STRING       Cloud Datastore database ID
  -n, --namespace=STRING        Cloud Datastore namespace
      --emulator-host=STRING    Cloud Datastore emulator host
                                ($DATASTORE_EMULATOR_HOST)
  -f, --force                   Force delete without confirmation
                                ($DATASTORE_CLI_FORCE_DELETE)
  -c, --commit                  Commit transaction without confirmation
  -s, --silent                  Silent mode
```

### dutil convert

Data format converters.

```
Usage: dutil convert <command>

Flags:
  -h, --help       Show context-sensitive help.
      --version    Show version

Commands:
  convert table

  convert key
```

#### dutil convert table

```
Usage: dutil convert table

Flags:
  -h, --help                   Show context-sensitive help.
      --version                Show version

  -f, --from="entity"          Type of JSON structure to convert to table
      --max-table-rows=1000    Maximum rows buffered per rendered table;
                               longer same-schema runs are split into multiple
                               tables to bound memory usage (<=0: unlimited)
```

To keep memory usage bounded for large streams, at most `--max-table-rows` rows are buffered per table: longer runs of same-schema rows are rendered as multiple consecutive tables, and column widths are computed per table. Pass `--max-table-rows=0` to render each same-schema run as a single table regardless of size.

Keys with a namespace render a single leading `Namespace` column, sourced from the leaf key.

#### dutil convert key

```
Usage: dutil convert key

Flags:
  -h, --help                Show context-sensitive help.
      --version             Show version

      --from="auto"         Source key format
      --to="encoded"        Result key format
  -n, --namespace=STRING    Override Cloud Datastore namespace for the whole key
                            path (empty value is ignored)
```

## Format

This command dumps and upsert (insert or update) with [JSON Lines](https://jsonlines.org/) format.
`dutil io lookup`, `dutil io query` and `dutil io gql` write it, and `dutil io insert`, `dutil io update`, `dutil io upsert` and `dutil convert table` read it.
The JSONs format written in TypeScript is following:

### Key

Key is a datastore key for entity.

```typescript
type Key = {
    namespace?: string
    kind: string
    name?: string
    id?: number // int64
    parent?: Key
}
```

### Entity

Entity is a datastore entity.

```typescript
type Entity = {
    key: Key
    properties?: Property[] // omitted in the output for an entity without properties
}
```

`dutil io lookup --with-metadata` adds a `metadata` member.
`dutil convert table` shows it. The commands that write to Datastore read it like the rest of the record, so it must be well-formed, but they do not write it.

### Property

Property is a property of datastore entity.

```typescript
type Property = {
    name: string
    noIndex?: true
} & Value
```

### Value

Value is a value of datastore property.
This is object has the properties `type` and `value`.
The data type of `value` is determined by the `type` value.

```typescript
type Value = {
    type: "array"
    value: Value[]
} | {
    type: "blob"
    value: string // standard base64-encoded string
} | {
    type: "bool"
    value: boolean
} | {
    type: "timestamp"
    value: string // RFC3339 format
} | {
    type: "entity"
    value: Property[] | { // the object form is written for an embedded entity with a key
        key?: Key
        properties?: Property[]
    }
} | {
    type: "float"
    value: number // float64
} | {
    type: "geo"
    value: GeoPoint // Explained in subsequent sections
} | {
    type: "int"
    value: number // int64
} | {
    type: "key"
    value: Key
} | {
    type: "null"
    value?: null
} | {
    type: "string"
    value: string
}
```

### GeoPoint

GeoPoint represents a geographical point with latitude and longitude coordinates.

```typescript
type GeoPoint = {
    lat: number // float64
    lng: number // float64
}
```

### Input validation

`dutil io insert`, `dutil io update` and `dutil io upsert` read and validate the whole input before they connect to Datastore, ask for confirmation or write anything.
If any record is invalid, the command fails and nothing is written, also with `--force`.

An error names the record by its 1-based number, and the invalid member by its path in the record.
Malformed or truncated JSON is reported with the byte offset in the whole input instead:

```
invalid input: record 2, properties[0].value[1].value: expected string, got number
invalid input: record 2, key: id and name are mutually exclusive
invalid input: record 3, offset 214: unexpected EOF
```

Every record must match the format above: a `value` has the JSON type that its `type` declares, and is `null` or omitted only for the type `null`.
Member names are matched case-insensitively and unknown members are ignored.
A duplicate member name in an object and invalid UTF-8 are errors.
`dutil convert table` reads its input with the same decoder and reports these errors the same way.

In addition, `dutil io insert`, `dutil io update` and `dutil io upsert` require that:

- Every record is an entity with a `key`. The `null` that `dutil io lookup` writes for a key without an entity is rejected like any other record that is not an entity.
- A key has a non-empty `kind` and at most one of `id` and `name`. Every ancestor key has an `id` or a `name`, and the same `namespace` as its child.
- The key of an entity may have neither `id` nor `name` for `insert` and `upsert`, in which case Datastore allocates an ID. `update` needs the `id` or the `name`, and so does a value of the type `key`. The key of an embedded entity is optional and may have neither.
- The property names of an entity, and of each embedded entity, are non-empty and unique. `__key__` is not a property name.
- An array does not directly contain another array.
- The `lat` of a geo point is between -90 and 90, and its `lng` between -180 and 180.

Limits of the Datastore service, such as the size of an indexed string, are not checked in advance.
They are reported after the confirmation, when the transaction is built or committed, and nothing is written in that case either.
