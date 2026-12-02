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
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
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
// and writes.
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
		return fmt.Errorf("mcp-gateway: sign-in to %s failed (status %d): check the administrator variables in ai-specs.env", c.base, resp.StatusCode)
	}
	for _, cookie := range resp.Cookies() {
		c.cookie = cookie.Name + "=" + cookie.Value
	}
	return nil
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
		return "", err
	}
	return row.UUID, nil
}

func (c *metamcpClient) updateServer(server metamcpServer) error {
	return c.mutate(metamcpServerProc+".update", serverBody(server, server.UUID), nil)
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
