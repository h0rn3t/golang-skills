# Import Organization

> Sources: source/golang-wiki/CodeReviewComments.md (Imports, Import Blank, Import Dot); source/google-go-styleguide/decisions.md (Import "blank"); source/uber-go-style/style.md (Import Group Ordering)
> Authority: advisory
> Last verified: 2026-09-10

## Import Grouping

Imports are organized in groups, with blank lines between them. The standard
library packages are always in the first group.

**Minimal grouping (Uber):** stdlib, then everything else.

**Extended grouping (Google):** stdlib → other → protocol buffers → side-effects.

```go
// Good: Full grouping with protos and side-effects
import (
    "fmt"
    "os"

    "github.com/dsnet/compress/flate"
    "golang.org/x/text/encoding"

    foopb "myproj/foo/proto/proto"

    _ "myproj/rpc/protocols/dial"
)
```

## Import Renaming

Keep the original import name by default. When renaming, use the same local
name for the same import across nearby files unless a collision prevents it.

- For collisions between imports, rename the most local or project-specific
  import when possible.
- For generated protocol buffer packages, remove underscores and add `pb`.
- You may rename an uninformative package (`v1`) or resolve a collision
  with a local variable.

## Blank Imports (`import _`)

Use side-effect imports (`import _ "pkg"`) only in `main` and tests that need them.

```go
// Good: Blank import in main package
package main

import (
	_ "image/jpeg"
	_ "time/tzdata"
)
```

In libraries, allow `import _ "embed"` in a file whose `//go:embed` fills
a `string` or `[]byte`. Without the import, the compiler reports
`go:embed requires import "embed"`.

```go
// Good: a library file embedding into a string
package schema

import _ "embed"

//go:embed schema.sql
var DDL string
```

## Dot Imports (`import .`)

**Do not** use dot imports. They make programs much harder to read. For example, `Quux` could name a
top-level identifier in the current package or in an imported package.

**Exception:** The `import .` form can be useful in tests that, due to circular
dependencies, cannot be made part of the package being tested:

```go
package foo_test

import (
	"bar/testutil" // also imports "foo"
	. "foo"
)
```
