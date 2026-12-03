//go:build tools

package deps

// The Go modules slice 1 builds on, recorded before the packages that use
// them exist, so that go.mod stays with the foundation and the integration
// work packages: Huma and its net/http adapter (the API and its OpenAPI
// file), argon2 (password hashing), and libopenapi (the OpenAPI 3.1 check).
// The build tag keeps this file out of every build; `go mod tidy` still
// reads it.
import (
	_ "github.com/danielgtaylor/huma/v2"
	_ "github.com/danielgtaylor/huma/v2/adapters/humago"
	_ "github.com/pb33f/libopenapi"
	_ "github.com/spf13/cobra"
	_ "golang.org/x/crypto/argon2"
)
