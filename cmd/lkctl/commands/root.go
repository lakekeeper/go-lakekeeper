// Package commands hosts the lkctl CLI built atop the OpenAPI-generated
// managementv1 client.
package commands

import (
	"os"

	"github.com/joho/godotenv"
	log "github.com/sirupsen/logrus"
	"github.com/spf13/cobra"

	"github.com/lakekeeper/go-lakekeeper/pkg/common"
	"github.com/lakekeeper/go-lakekeeper/pkg/core"
	"github.com/lakekeeper/go-lakekeeper/pkg/version"
)

func init() {
	log.SetOutput(os.Stderr)
	log.SetLevel(log.InfoLevel)
	if err := godotenv.Load(); err != nil {
		log.Debug("no .env file found: ", err)
	}
}

// NewCommand returns the lkctl root command with all subcommands registered.
func NewCommand() *cobra.Command {
	opts := clientOptions{}

	cmd := &cobra.Command{
		Use:               cliName,
		Short:             "Command-line client for the Lakekeeper Iceberg catalog.",
		Version:           version.GetVersion().Version,
		SilenceErrors:     true,
		SilenceUsage:      true,
		DisableAutoGenTag: true,
		PersistentPreRun: func(*cobra.Command, []string) {
			log.SetFormatter(&log.TextFormatter{DisableColors: true, FullTimestamp: true})
			if opts.debug {
				log.SetLevel(log.DebugLevel)
			}
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}

	cmd.PersistentFlags().StringVar(&opts.baseURL, "base-url",
		common.GetEnvOr(common.EnvBaseURL, common.DefaultBaseURL),
		"Lakekeeper base URL; or set "+common.EnvBaseURL)
	cmd.PersistentFlags().StringVar(&opts.authMode, "auth-mode",
		common.GetEnvOr(common.EnvAuthMode, common.DefaultAuthMode),
		"Authentication mode: oauth2 | token | k8s; or set "+common.EnvAuthMode)
	cmd.PersistentFlags().StringVar(&opts.tokenURL, "token-url",
		common.GetEnvOr(common.EnvTokenURL, ""),
		"OAuth2 token endpoint (auth-mode=oauth2); or set "+common.EnvTokenURL)
	cmd.PersistentFlags().StringVar(&opts.clientID, "client-id",
		common.GetEnvOr(common.EnvClientID, ""),
		"OAuth2 client_id (auth-mode=oauth2); or set "+common.EnvClientID)
	cmd.PersistentFlags().StringVar(&opts.clientSecret, "client-secret",
		common.GetEnvOr(common.EnvClientSecret, ""),
		"OAuth2 client_secret (auth-mode=oauth2); or set "+common.EnvClientSecret)
	cmd.PersistentFlags().StringSliceVar(&opts.scope, "scopes",
		common.GetEnvSlice(common.EnvScope, " ", common.DefaultScope),
		"OAuth2 scopes (auth-mode=oauth2); or set "+common.EnvScope)
	cmd.PersistentFlags().StringVar(&opts.resource, "resource",
		common.GetEnvOr(common.EnvResource, ""),
		"Resource indicator (RFC 8707) for OAuth2 token requests: the server URL or a token audience URN (auth-mode=oauth2); or set "+common.EnvResource)
	cmd.PersistentFlags().StringVar(&opts.accessToken, "access-token",
		common.GetEnvOr(common.EnvAccessToken, ""),
		"Static bearer token (auth-mode=token); or set "+common.EnvAccessToken)
	cmd.PersistentFlags().StringVar(&opts.k8sTokenPath, "k8s-token-path",
		common.GetEnvOr(common.EnvK8sTokenPath, core.DefaultK8sServiceAccountTokenPath),
		"Path to the Kubernetes service-account token (auth-mode=k8s); or set "+common.EnvK8sTokenPath)
	cmd.PersistentFlags().BoolVar(&opts.bootstrap, "bootstrap",
		common.GetBoolEnv(common.EnvBootstrap),
		"Bootstrap the server with the current user; or set "+common.EnvBootstrap)
	cmd.PersistentFlags().BoolVar(&opts.debug, "debug", false, "Enable debug logging")

	cmd.AddCommand(newCatalogCmd())
	cmd.AddCommand(newCedarCmd(&opts))
	cmd.AddCommand(newProjectCmd(&opts))
	cmd.AddCommand(newRoleCmd(&opts))
	cmd.AddCommand(newServerCmd(&opts))
	cmd.AddCommand(newTaskQueueCmd(&opts))
	cmd.AddCommand(newUserCmd(&opts))
	cmd.AddCommand(newVersionCmd(&opts))
	cmd.AddCommand(newWarehouseCmd(&opts))
	cmd.AddCommand(newWhoamiCmd(&opts))

	checkSupportedVersionsAfter(cmd)
	return cmd
}

// checkSupportedVersionsAfter makes every command in the tree run with a
// fresh run state in its context, then the supported-version check on its
// stderr after its own work, whether that succeeded or failed, so the
// warning comes before main prints the error.
func checkSupportedVersionsAfter(cmd *cobra.Command) {
	for _, sub := range cmd.Commands() {
		checkSupportedVersionsAfter(sub)
	}
	run := cmd.RunE
	if run == nil {
		return
	}
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		state := &runState{}
		cmd.SetContext(withRunState(cmd.Context(), state))
		err := run(cmd, args)
		state.checkSupportedVersions(cmd.ErrOrStderr())
		return err
	}
}
