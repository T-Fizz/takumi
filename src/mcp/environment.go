package mcp

import (
	"context"
	"fmt"
	"io"
	"strings"

	gomcp "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/tfitz/takumi/src/executor"
	"github.com/tfitz/takumi/src/workspace"
)

var envSetupTool = gomcp.NewTool("takumi_env_setup",
	gomcp.WithDescription("Install dependencies for one package using its runtime.setup shell commands. Preview by default. Confirmed commands can access the network and change files with your permissions. Returns a preview, completion count or failed step number."),
	gomcp.WithSchemaAdditionalProperties(false),
	gomcp.WithString("package", gomcp.Required(), gomcp.Description("One exact package name from takumi_status with runtime.setup configured.")),
	gomcp.WithBoolean("confirm", gomcp.DefaultBool(false), gomcp.Description("Set true after reviewing the preview to run setup and invalidate cached results for this package and its dependents.")),
)

var envCleanTool = gomcp.NewTool("takumi_env_clean",
	gomcp.WithDescription("Remove one package's local runtime directory under .takumi/envs. Preview by default. Returns the target path or reports an absent environment. Leaves source files and build outputs alone."),
	gomcp.WithSchemaAdditionalProperties(false),
	gomcp.WithOpenWorldHintAnnotation(false),
	gomcp.WithIdempotentHintAnnotation(true),
	gomcp.WithString("package", gomcp.Required(), gomcp.Description("One exact package name from takumi_status. Paths and wildcards are not accepted.")),
	gomcp.WithBoolean("confirm", gomcp.DefaultBool(false), gomcp.Description("Set true after reviewing the path to delete the directory and invalidate cached results for this package and its dependents.")),
)

func environmentHandler(ws *workspace.Info, action func(context.Context, *executor.Environment, bool) (string, error)) server.ToolHandlerFunc {
	return func(ctx context.Context, req gomcp.CallToolRequest) (*gomcp.CallToolResult, error) {
		args := req.GetArguments()
		name, ok := args["package"].(string)
		if !ok || strings.TrimSpace(name) == "" {
			return gomcp.NewToolResultError("package must be one non-empty package name"), nil
		}
		confirm := false
		for field, value := range args {
			switch field {
			case "package":
				continue
			case "confirm":
				confirm, ok = value.(bool)
				if !ok {
					return gomcp.NewToolResultError("confirm must be a boolean"), nil
				}
			default:
				return gomcp.NewToolResultError(fmt.Sprintf("unknown argument %q", field)), nil
			}
		}
		current, err := refreshPackage(ws, name)
		if err != nil {
			return gomcp.NewToolResultError(err.Error()), nil
		}
		env, err := executor.InspectEnvironment(current, name)
		if err != nil {
			return gomcp.NewToolResultError(err.Error()), nil
		}
		text, err := action(ctx, env, confirm)
		if err != nil {
			return gomcp.NewToolResultError(err.Error()), nil
		}
		return gomcp.NewToolResultText(text), nil
	}
}

func setupEnvironment(ctx context.Context, env *executor.Environment, confirm bool) (string, error) {
	if len(env.Commands) == 0 {
		return "", fmt.Errorf("no runtime.setup commands defined for this package")
	}
	if !confirm {
		return fmt.Sprintf("Setup preview for %s\n%s\nSet confirm to true to run these commands.", env.Dir, strings.Join(env.Commands, "\n")), nil
	}
	// Installers can print credentials. Keep their output off the protocol.
	if err := env.Setup(ctx, io.Discard, io.Discard); err != nil {
		return "", err
	}
	return fmt.Sprintf("Completed %d setup commands for %s.", len(env.Commands), env.Dir), nil
}

func cleanEnvironment(_ context.Context, env *executor.Environment, confirm bool) (string, error) {
	if !env.Exists() {
		return "No environment at " + env.Dir, nil
	}
	if !confirm {
		return "Cleanup preview: " + env.Dir + "\nSet confirm to true to remove this directory.", nil
	}
	if err := env.Clean(); err != nil {
		return "", err
	}
	return "Removed " + env.Dir, nil
}
