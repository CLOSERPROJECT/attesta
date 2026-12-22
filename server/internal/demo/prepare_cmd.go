package demo

import (
	"context"
	"fmt"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
)

// Prepare waits for Appwrite, creates its project and key, and seeds; it does nothing
// unless ATTESTA_SEED is set. args are the flags of the prepare command.
func Prepare(ctx context.Context, args []string) error {
	policy, rest, err := parsePrepareArgs(args)
	if err != nil {
		return err
	}
	if len(rest) > 0 {
		return fmt.Errorf("prepare: unexpected arguments: %s", strings.Join(rest, " "))
	}

	deps := prepareDeps{Policy: policy}

	return prepareDemo(ctx, deps.withSeedRunner(func(ctx context.Context, creds identity.Config) error {
		return runSeedSession(ctx, nil, false, org.SeedTargetBoth, false, &creds)
	}))
}

func (d prepareDeps) withSeedRunner(seed func(context.Context, identity.Config) error) prepareDeps {
	d.Seed = seed
	return d
}

func parsePrepareArgs(args []string) (policy string, rest []string, err error) {
	policy = preparePolicyCoolify
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--help", arg == "-h":
			return "", nil, fmt.Errorf("usage: attesta prepare [--policy=coolify|worktree]")
		case arg == "--policy":
			if i+1 >= len(args) {
				return "", nil, fmt.Errorf("prepare: --policy requires a value (coolify or worktree)")
			}
			i++
			normalized, nerr := normalizePreparePolicy(args[i])
			if nerr != nil {
				return "", nil, nerr
			}
			policy = normalized
		case strings.HasPrefix(arg, "--policy="):
			normalized, nerr := normalizePreparePolicy(strings.TrimPrefix(arg, "--policy="))
			if nerr != nil {
				return "", nil, nerr
			}
			policy = normalized
		case strings.HasPrefix(arg, "-"):
			return "", nil, fmt.Errorf("prepare: unknown flag %s", arg)
		default:
			rest = append(rest, arg)
		}
	}
	return policy, rest, nil
}
