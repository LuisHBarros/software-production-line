package store

// migrations make the schema. The first one has the number 1, and each ends with setting its number as
// the user_version of the database. One that was released never changes: a new one comes after it.
var migrations []string
