package loaders

import (
	"fmt"
	"strings"

	"github.com/tinyauthapp/paerser/cli"
)

// CompositeLoader applies every configuration source to the same
// configuration struct instead of stopping at the first source that has
// values. Sources are applied from the lowest to the highest precedence
// (config file, environment variables, CLI flags), so a value set in a
// higher-precedence source overrides the same value from a lower one,
// while values only set in a lower-precedence source are kept.
type CompositeLoader struct{}

func (c *CompositeLoader) Load(args []string, cmd *cli.Command) (bool, error) {
	sources := []struct {
		name   string
		loader cli.ResourceLoader
	}{
		{"config file", &FileLoader{}},
		{"environment variables", &EnvLoader{}},
		{"CLI flags", &FlagLoader{}},
	}

	applied := make([]string, 0, len(sources))

	for _, source := range sources {
		done, err := source.loader.Load(args, cmd)

		if err != nil {
			return false, err
		}

		if done {
			applied = append(applied, source.name)
		}
	}

	if len(applied) == 0 {
		return false, nil
	}

	fmt.Printf("Loaded configuration from: %s\n", strings.Join(applied, ", "))

	return true, nil
}
