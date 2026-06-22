package main

import (
	"fmt"
	"net/url"

	"github.com/coder/coder/v2/codersdk"
	"github.com/coder/coder/v2/forge/identity/bridge"
)

// newCoderClient returns a *codersdk.Client configured from environment variables.
// *codersdk.Client directly implements bridge.CoderClient.
func newCoderClient() bridge.CoderClient {
	rawURL := mustEnv("CODER_URL")
	u, err := url.Parse(rawURL)
	if err != nil {
		fmt.Printf("fatal: CODER_URL is not a valid URL: %v\n", err)
		panic(err)
	}
	return codersdk.New(u, codersdk.WithSessionToken(mustEnv("CODER_TOKEN")))
}
