package sync

// MetaMCP management client for the mcp-gateway recipe in managed mode.
//
// The management API is tRPC over plain JSON behind a better-auth session
// cookie: an `sk_mt_...` API key authenticates MCP endpoints only, never the
// management API (verified against a live instance). tRPC is reached at
// {base}/trpc/frontend/frontend.<router>.<procedure>, queries with ?input=<json>
// and mutations with a JSON body, and every reply wraps
// {"result":{"data":{"success":bool,"data":...,"message":...}}}: the business
// outcome is `success`, not the HTTP status.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"sort"
	"strings"
	"time"
)

const (
	metamcpTRPCPrefix     = "/trpc/frontend/frontend."
	metamcpSignInPath     = "/api/auth/sign-in/email"
	metamcpRequestTimeout = 20 * time.Second
	metamcpServerSTDIO    = "STDIO"
	metamcpServerHTTP     = "STREAMABLE_HTTP"
	metamcpNamespaceProc  = "namespaces"
	metamcpServerProc     = "mcpServers"
	metamcpEndpointProc   = "endpoints"
	metamcpEndpointAPIKey = "apiKey"
)

// metamcpServer is one gateway server row, reduced to the fields this CLI reads
// and writes. secrets records resolved env/header values so a rejected gateway
// response that echoes the payload never leaks credentials into CLI output.
type metamcpServer struct {
	UUID        string
	Name        string
	Description string
	Type        string
	Command     string
	Args        []string
	Env         map[string]string
	URL         string
	Headers     map[string]string
	secrets     []string
}

// metamcpClient holds the session of one sync.
type metamcpClient struct {
	base   string
	http   *http.Client
	cookie string
}

func newMetaMCPClient(base string) *metamcpClient {
	jar, _ := cookiejar.New(nil)
	return &metamcpClient{
		base: strings.TrimRight(base, "/"),
		http: &http.Client{Timeout: metamcpRequestTimeout, Jar: jar},
	}
}

// signUp creates the account the guided bootstrap needs. MetaMCP's own env
// bootstrap is unreliable, so the CLI creates the administrator through the same
// better-auth route the UI uses.
func (c *metamcpClient) signUp(email, password, name string) error {
	body, err := json.Marshal(map[string]string{"email": email, "password": password, "name": name})
	if err != nil {
		return err
	}
	resp, err := c.http.Post(c.base+"/api/auth/sign-up/email", "application/json", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("mcp-gateway: sign-up on %s failed: %w", c.base, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("mcp-gateway: sign-up on %s refused (status %d): %s", c.base, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	for _, cookie := range resp.Cookies() {
		c.cookie = cookie.Name + "=" + cookie.Value
	}
	return nil
}

// signIn opens the better-auth session every management call rides on.
func (c *metamcpClient) signIn(email, password string) error {
	body, err := json.Marshal(map[string]string{"email": email, "password": password})
	if err != nil {
		return err
	}
	resp, err := c.http.Post(c.base+metamcpSignInPath, "application/json", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("mcp-gateway: sign-in to %s failed: %w", c.base, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		// The body may echo the attempt; never surface it.
		return fmt.Errorf("mcp-gateway: sign-in to %s failed (status %d): check the administrator variables (ai-specs credentials, ai-specs.env or the environment)", c.base, resp.StatusCode)
	}
	for _, cookie := range resp.Cookies() {
		c.cookie = cookie.Name + "=" + cookie.Value
	}
	return nil
}

// callRaw runs one procedure and returns the raw result payload: the apiKeys
// procedures answer the object itself, without the success/data envelope.
func (c *metamcpClient) callRaw(method, path string, body []byte) (json.RawMessage, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, path, reader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("content-type", "application/json")
	}
	if c.cookie != "" {
		req.Header.Set("cookie", c.cookie)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var env metamcpEnvelope
	if err := json.Unmarshal(raw, &env); err == nil && env.Result.Data.Success && len(env.Result.Data.Data) > 0 {
		return env.Result.Data.Data, nil
	}
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err == nil {
		if inner, ok := probe["result"]; ok {
			var wrapped map[string]json.RawMessage
			if json.Unmarshal(inner, &wrapped) == nil {
				if data, ok := wrapped["data"]; ok {
					return data, nil
				}
			}
		}
	}
	return raw, nil
}

// unwrapPayload accepts both answer shapes: the bare object and the
// success/data envelope.
func unwrapPayload(raw json.RawMessage, payload any) error {
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err == nil {
		if inner, ok := probe["data"]; ok {
			if _, wrapped := probe["success"]; wrapped {
				return json.Unmarshal(inner, payload)
			}
		}
	}
	return json.Unmarshal(raw, payload)
}

// envelope is the tRPC reply the API always wraps its business answer in.
type metamcpEnvelope struct {
	Result struct {
		Data struct {
			Success bool            `json:"success"`
			Data    json.RawMessage `json:"data"`
			Message string          `json:"message"`
		} `json:"data"`
	} `json:"result"`
}

// query runs one read procedure: tRPC serves queries as GET with ?input=<json>.
func (c *metamcpClient) query(proc string, input any, payload any) error {
	raw := "{}"
	if input != nil {
		encoded, err := json.Marshal(input)
		if err != nil {
			return err
		}
		raw = string(encoded)
	}
	path := c.base + metamcpTRPCPrefix + proc + "?input=" + url.QueryEscape(raw)
	return c.do(http.MethodGet, path, nil, proc, payload)
}

// mutate runs one write procedure: tRPC serves mutations as POST with a JSON
// body. A query posted here is refused with METHOD_NOT_SUPPORTED.
func (c *metamcpClient) mutate(proc string, body any, payload any) error {
	encoded, err := json.Marshal(body)
	if err != nil {
		return err
	}
	return c.do(http.MethodPost, c.base+metamcpTRPCPrefix+proc, encoded, proc, payload)
}

func (c *metamcpClient) do(method, path string, body []byte, proc string, payload any) error {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, path, reader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("content-type", "application/json")
	}
	if c.cookie != "" {
		req.Header.Set("cookie", c.cookie)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("mcp-gateway: %s failed: %w", proc, err)
	}
	defer resp.Body.Close()
	raw, readErr := io.ReadAll(resp.Body)
	if readErr != nil {
		return fmt.Errorf("mcp-gateway: %s: %w", proc, readErr)
	}
	var env metamcpEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return fmt.Errorf("mcp-gateway: %s returned an unreadable answer (status %d)", proc, resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK || !env.Result.Data.Success {
		message := strings.TrimSpace(env.Result.Data.Message)
		if message == "" {
			// Validation failures answer with a raw error document, not the
			// envelope: its first bytes name the offending field.
			message = fmt.Sprintf("status %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
		}
		return fmt.Errorf("mcp-gateway: %s refused: %s", proc, message)
	}
	if payload == nil || len(env.Result.Data.Data) == 0 {
		return nil
	}
	if err := json.Unmarshal(env.Result.Data.Data, payload); err != nil {
		return fmt.Errorf("mcp-gateway: %s returned an unexpected shape: %w", proc, err)
	}
	return nil
}

type metamcpServerRow struct {
	UUID        string            `json:"uuid"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Type        string            `json:"type"`
	Command     string            `json:"command"`
	Args        []string          `json:"args"`
	Env         map[string]string `json:"env"`
	URL         string            `json:"url"`
	Headers     map[string]string `json:"headers"`
}

func serverFromRow(row metamcpServerRow) metamcpServer {
	return metamcpServer{
		UUID: row.UUID, Name: row.Name, Description: row.Description, Type: row.Type,
		Command: row.Command, Args: row.Args, Env: row.Env, URL: row.URL, Headers: row.Headers,
	}
}

func (c *metamcpClient) listServers() ([]metamcpServer, error) {
	var rows []metamcpServerRow
	if err := c.query(metamcpServerProc+".list", nil, &rows); err != nil {
		return nil, err
	}
	out := make([]metamcpServer, 0, len(rows))
	for _, row := range rows {
		out = append(out, serverFromRow(row))
	}
	return out, nil
}

// createServer registers one server and returns its uuid.
func (c *metamcpClient) createServer(server metamcpServer) (string, error) {
	body := serverBody(server, "")
	var row metamcpServerRow
	if err := c.mutate(metamcpServerProc+".create", body, &row); err != nil {
		return "", redactServerSecrets(err, server)
	}
	return row.UUID, nil
}

func (c *metamcpClient) updateServer(server metamcpServer) error {
	if err := c.mutate(metamcpServerProc+".update", serverBody(server, server.UUID), nil); err != nil {
		return redactServerSecrets(err, server)
	}
	return nil
}

// redactServerSecrets strips any resolved credentials or HTTP header values
// echoed back by MetaMCP in a rejected request error before returning it.
func redactServerSecrets(err error, server metamcpServer) error {
	if err == nil {
		return nil
	}
	seen := map[string]bool{}
	var needles []string
	add := func(val string) {
		val = strings.TrimSpace(val)
		if val == "" {
			return
		}
		record := func(s string) {
			if s == "" || seen[s] {
				return
			}
			seen[s] = true
			needles = append(needles, s)
		}
		record(val)
		if enc, mErr := json.Marshal(val); mErr == nil && len(enc) >= 2 {
			record(string(enc[1 : len(enc)-1]))
		}
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		if eErr := enc.Encode(val); eErr == nil {
			s := strings.TrimSuffix(buf.String(), "\n")
			if len(s) >= 2 {
				record(s[1 : len(s)-1])
			}
		}
	}
	for _, s := range server.secrets {
		add(s)
	}
	for _, h := range server.Headers {
		add(h)
		if _, tail, ok := strings.Cut(strings.TrimSpace(h), " "); ok {
			add(tail)
		}
	}
	if len(needles) == 0 {
		return err
	}
	sort.Slice(needles, func(i, j int) bool { return len(needles[i]) > len(needles[j]) })
	msg := err.Error()
	for _, needle := range needles {
		msg = strings.ReplaceAll(msg, needle, "[REDACTED]")
	}
	return errors.New(msg)
}

func (c *metamcpClient) deleteServer(uuid string) error {
	return c.mutate(metamcpServerProc+".delete", map[string]any{"uuid": uuid}, nil)
}

// serverBody is the create/update payload. update also carries the uuid; the
// API documents that a STDIO row carries command and an HTTP row carries url,
// never both.
func serverBody(server metamcpServer, uuid string) map[string]any {
	// The API validates these as objects and arrays: sending nil (JSON null)
	// for one of them is a 400, so every payload carries the empty shape.
	args := server.Args
	if args == nil {
		args = []string{}
	}
	env := server.Env
	if env == nil {
		env = map[string]string{}
	}
	headers := server.Headers
	if headers == nil {
		headers = map[string]string{}
	}
	body := map[string]any{
		"name":        server.Name,
		"type":        server.Type,
		"args":        args,
		"env":         env,
		"headers":     headers,
		"description": server.Description,
	}
	if uuid != "" {
		body["uuid"] = uuid
	}
	if server.Type == metamcpServerSTDIO {
		body["command"] = server.Command
	} else {
		body["url"] = server.URL
	}
	return body
}

type metamcpNamespaceRow struct {
	UUID    string `json:"uuid"`
	Name    string `json:"name"`
	Servers []struct {
		UUID string `json:"uuid"`
		Name string `json:"name"`
	} `json:"servers"`
}

func (c *metamcpClient) listNamespaces() ([]metamcpNamespaceRow, error) {
	var rows []metamcpNamespaceRow
	if err := c.query(metamcpNamespaceProc+".list", nil, &rows); err != nil {
		return nil, err
	}
	return rows, nil
}

func (c *metamcpClient) getNamespace(uuid string) (metamcpNamespaceRow, error) {
	var row metamcpNamespaceRow
	err := c.query(metamcpNamespaceProc+".get", map[string]any{"uuid": uuid}, &row)
	return row, err
}

func (c *metamcpClient) createNamespace(name string, members []string) (string, error) {
	var row metamcpNamespaceRow
	body := map[string]any{"name": name, "mcpServerUuids": members}
	if err := c.mutate(metamcpNamespaceProc+".create", body, &row); err != nil {
		return "", err
	}
	return row.UUID, nil
}

// updateNamespace replaces the member set: the caller must pass our servers plus
// every member it must not touch.
func (c *metamcpClient) updateNamespace(uuid, name string, members []string) error {
	body := map[string]any{"uuid": uuid, "name": name, "mcpServerUuids": members}
	return c.mutate(metamcpNamespaceProc+".update", body, nil)
}

// metamcpEndpointRow reads both spellings on purpose: the API accepts
// camelCase input and answers in snake_case.
type metamcpEndpointRow struct {
	UUID         string `json:"uuid"`
	Name         string `json:"name"`
	Namespace    string `json:"namespace_uuid"`
	NamespaceAlt string `json:"namespaceUuid"`
}

func (e metamcpEndpointRow) namespaceUUID() string {
	if e.Namespace != "" {
		return e.Namespace
	}
	return e.NamespaceAlt
}

func (c *metamcpClient) listEndpoints() ([]metamcpEndpointRow, error) {
	var rows []metamcpEndpointRow
	if err := c.query(metamcpEndpointProc+".list", nil, &rows); err != nil {
		return nil, err
	}
	return rows, nil
}

func (c *metamcpClient) createEndpoint(name, namespaceUUID string) error {
	body := map[string]any{
		"name":                name,
		"namespaceUuid":       namespaceUUID,
		"enableClientMaxRate": false,
		"enableMaxRate":       false,
		"enableApiKeyAuth":    true,
		"createMcpServer":     false,
	}
	return c.mutate(metamcpEndpointProc+".create", body, nil)
}

func (c *metamcpClient) updateEndpoint(uuid, name, namespaceUUID string) error {
	body := map[string]any{
		"uuid":                uuid,
		"name":                name,
		"namespaceUuid":       namespaceUUID,
		"enableClientMaxRate": false,
		"enableMaxRate":       false,
		"enableApiKeyAuth":    true,
	}
	return c.mutate(metamcpEndpointProc+".update", body, nil)
}

// mcpEndpointURL is the public URL of one project endpoint.
func mcpEndpointURL(base, endpointName string) string {
	base = strings.TrimRight(base, "/")
	u, err := url.Parse(base)
	if err != nil || u.Host == "" {
		return base + "/metamcp/" + endpointName + "/mcp"
	}
	return strings.TrimRight(u.String(), "/") + "/metamcp/" + url.PathEscape(endpointName) + "/mcp"
}

type metamcpAPIKeyRow struct {
	UUID string `json:"uuid"`
	Name string `json:"name"`
	Key  string `json:"key"`
}

type metamcpAPIKeyList struct {
	APIKeys []metamcpAPIKeyRow `json:"apiKeys"`
}

// ensureAPIKey returns the value of the key called name, creating it when the
// account has none. The value is a secret: it never leaves this call's result.
func (c *metamcpClient) ensureAPIKey(name string) (string, bool, error) {
	if key, err := c.findAPIKey(name); err != nil || key != "" {
		return key, false, err
	}
	body, marshalErr := json.Marshal(map[string]any{"name": name})
	if marshalErr != nil {
		return "", false, marshalErr
	}
	createdRaw, err := c.callRaw(http.MethodPost, c.base+metamcpTRPCPrefix+"apiKeys.create", body)
	if err != nil {
		return "", false, fmt.Errorf("mcp-gateway: apiKeys.create failed: %w", err)
	}
	var created metamcpAPIKeyRow
	if err := unwrapPayload(createdRaw, &created); err != nil {
		return "", false, fmt.Errorf("mcp-gateway: apiKeys.create returned an unexpected shape: %w", err)
	}
	if created.Key == "" {
		return "", false, fmt.Errorf("mcp-gateway: the gateway created %q without returning its value", name)
	}
	return created.Key, true, nil
}

// GatewayAPIKeyName names the endpoint key in the gateway: the first boot
// creates it and sync looks it up.
const GatewayAPIKeyName = "ai-specs-endpoint"

// findAPIKey returns the value of the key called name, "" when there is none.
func (c *metamcpClient) findAPIKey(name string) (string, error) {
	raw, err := c.callRaw(http.MethodGet, c.base+metamcpTRPCPrefix+"apiKeys.list?input=%7B%7D", nil)
	if err != nil {
		return "", fmt.Errorf("mcp-gateway: apiKeys.list failed: %w", err)
	}
	var list metamcpAPIKeyList
	if err := unwrapPayload(raw, &list); err != nil {
		return "", fmt.Errorf("mcp-gateway: apiKeys.list returned an unexpected shape: %w", err)
	}
	for _, row := range list.APIKeys {
		if row.Name != name || row.Key == "" {
			continue
		}
		return row.Key, nil
	}
	return "", nil
}

// GatewayBootstrap is the outcome of the guided first boot.
type GatewayBootstrap struct {
	APIKey       string
	CreatedAdmin bool
	CreatedKey   bool
}

// ErrSignUpOpen means anyone who reaches the gateway can still create an account.
var ErrSignUpOpen = errors.New("registration is still open")

// closeSignUp disables registration through the form and through SSO.
func (c *metamcpClient) closeSignUp() error {
	for _, proc := range []string{"config.setSignupDisabled", "config.setSsoSignupDisabled"} {
		if err := c.mutate(proc, map[string]bool{"disabled": true}, nil); err != nil {
			return fmt.Errorf("mcp-gateway: %w on %s; run `ai-specs gateway up` again, or close it in the MetaMCP settings: %w", ErrSignUpOpen, c.base, err)
		}
	}
	return nil
}

// EnsureGatewayAdmin signs in (creating the account when needed) and returns an
// endpoint API key, creating it under keyName when absent. Any signed-in user
// can create STDIO servers, which run commands, so creating the administrator
// also closes registration. The key comes after that, so without a key a former
// first boot did not get there and it is closed now; closeSignUp always closes it.
func EnsureGatewayAdmin(base, email, password, name, keyName string, closeSignUp bool) (GatewayBootstrap, error) {
	var out GatewayBootstrap
	client := newMetaMCPClient(base)
	if err := client.signIn(email, password); err != nil {
		if signUpErr := client.signUp(email, password, name); signUpErr != nil {
			return out, fmt.Errorf("mcp-gateway: no session on %s: %v; and %w", base, err, signUpErr)
		}
		out.CreatedAdmin = true
	}
	if !out.CreatedAdmin && !closeSignUp {
		key, err := client.findAPIKey(keyName)
		if err != nil {
			return out, err
		}
		closeSignUp = key == ""
	}
	if out.CreatedAdmin || closeSignUp {
		if err := client.closeSignUp(); err != nil {
			return out, err
		}
	}
	key, created, err := client.ensureAPIKey(keyName)
	if err != nil {
		return out, err
	}
	out.APIKey, out.CreatedKey = key, created
	return out, nil
}
