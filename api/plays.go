package api

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

type PlayState string

const (
	StateCreated    PlayState = "CREATED"
	StateWarmingUp  PlayState = "WARMING_UP"
	StateWarmedUp   PlayState = "WARMED_UP"
	StateStarting   PlayState = "STARTING"
	StateRunning    PlayState = "RUNNING"
	StateStopping   PlayState = "STOPPING"
	StateStopped    PlayState = "STOPPED"
	StateDestroying PlayState = "DESTROYING"
	StateDestroyed  PlayState = "DESTROYED"
	StateFailed     PlayState = "FAILED"
)

type StateEvent struct {
	State PlayState `json:"state" yaml:"state"`
	Error bool      `json:"error,omitempty" yaml:"error,omitempty"`
	At    string    `json:"at" yaml:"at"`
}

type MachineState string

const (
	MachineStateCreated   MachineState = "CREATED"
	MachineStateWarmingUp MachineState = "WARMING_UP"
	MachineStateWarmedUp  MachineState = "WARMED_UP"
	MachineStateStarting  MachineState = "STARTING"
	MachineStateRunning   MachineState = "RUNNING"
	MachineStateRebooting MachineState = "REBOOTING"
	MachineStateStopping  MachineState = "STOPPING"
	MachineStateStopped   MachineState = "STOPPED"
)

type MachineStatus struct {
	Name       string       `json:"name" yaml:"name"`
	State      MachineState `json:"state" yaml:"state"`
	Conditions []Condition  `json:"conditions,omitempty" yaml:"conditions,omitempty"`
}

// machineReadyCondition is the conductor-reported condition that flips to "True"
// once a machine is actually reachable (its sshd accepts connections), as opposed
// to merely being RUNNING.
const machineReadyCondition = "Ready"

type Condition struct {
	Name             string    `json:"name" yaml:"name"`
	Status           string    `json:"status" yaml:"status"`
	LastTransitionAt time.Time `json:"lastTransitionAt" yaml:"lastTransitionAt"`
	Message          string    `json:"message,omitempty" yaml:"message,omitempty"`
}

type PlayStatus struct {
	FactoryID   string          `json:"factoryId" yaml:"factoryId"`
	StateEvents []StateEvent    `json:"stateEvents" yaml:"stateEvents"`
	Machines    []MachineStatus `json:"machines,omitempty" yaml:"machines,omitempty"`
}

type Play struct {
	ID string `json:"id" yaml:"id"`

	Title       string `json:"title" yaml:"title"`
	CreatedAt   string `json:"createdAt" yaml:"createdAt"`
	UpdatedAt   string `json:"updatedAt" yaml:"updatedAt"`
	LastStateAt string `json:"lastStateAt" yaml:"lastStateAt"`

	ExpiresIn int `json:"expiresIn" yaml:"expiresIn"`

	MaxPlayTime string `json:"maxPlayTime,omitempty" yaml:"maxPlayTime,omitempty"`

	Status *PlayStatus `json:"status,omitempty" yaml:"status,omitempty"`

	Playground Playground `json:"playground" yaml:"playground"`

	// The Bare VM the play is a standalone run of, if it's one.
	BareVM string `json:"bareVM,omitempty" yaml:"bareVM,omitempty"`

	TutorialName string `json:"tutorialName,omitempty" yaml:"tutorialName"`

	Tutorial *struct {
		Name  string `json:"name" yaml:"name"`
		Title string `json:"title" yaml:"title"`
	} `json:"tutorial,omitempty" yaml:"tutorial"`

	ChallengeName string `json:"challengeName,omitempty" yaml:"challengeName"`

	Challenge *struct {
		Name  string `json:"name" yaml:"name"`
		Title string `json:"title" yaml:"title"`
	} `json:"challenge,omitempty" yaml:"challenge"`

	CourseName string `json:"courseName,omitempty" yaml:"courseName"`

	Course *struct {
		Name  string `json:"name" yaml:"name"`
		Title string `json:"title" yaml:"title"`
	} `json:"course,omitempty" yaml:"course"`

	LessonPath string `json:"lessonPath,omitempty" yaml:"lessonPath"`

	Lesson *struct {
		Name  string `json:"name" yaml:"name"`
		Title string `json:"title" yaml:"title"`
	} `json:"lesson,omitempty" yaml:"lesson"`

	PageURL string `json:"pageUrl" yaml:"pageUrl"`

	Machines []Machine `json:"machines" yaml:"machines"`

	Tasks map[string]PlayTask `json:"tasks,omitempty" yaml:"tasks,omitempty"`
}

func (p *Play) GetMachine(name string) *Machine {
	for _, m := range p.Machines {
		if m.Name == name {
			return &m
		}
	}
	return nil
}

func (p *Play) MachineState(name string) MachineState {
	if p.Status == nil {
		return ""
	}
	for _, m := range p.Status.Machines {
		if m.Name == name {
			return m.State
		}
	}
	return ""
}

func (p *Play) FactoryID() string {
	if p.Status == nil {
		return ""
	}
	return p.Status.FactoryID
}

func (p *Play) State() PlayState {
	// Older plays don't have a status
	if p.Status == nil || len(p.Status.StateEvents) == 0 {
		return ""
	}
	return p.Status.StateEvents[len(p.Status.StateEvents)-1].State
}

func (p *Play) StateIs(state PlayState) bool {
	return p.State() == state
}

func (p *Play) IsActive() bool {
	// All but the terminal states
	return !p.StateIs(StateStopped) && !p.StateIs(StateDestroyed)
}

func (p *Play) IsInitialized() bool {
	for _, task := range p.Tasks {
		if task.Init && task.Status != PlayTaskStatusCompleted {
			return false
		}
	}
	return true
}

// IsBroken reports whether the play itself (not one of its tasks) has failed
// or is being torn down, so it will never become ready. The second return
// value explains why, using the failed machine conditions when there are any
// (e.g. "target-01: drive 0: could not create overlay drive volume").
func (p *Play) IsBroken() (bool, string) {
	if p.Status == nil {
		return false, ""
	}

	failed := false
	for _, ev := range p.Status.StateEvents {
		if ev.Error || ev.State == StateFailed {
			failed = true
		}
	}

	var reasons []string
	for _, m := range p.Status.Machines {
		for _, c := range m.Conditions {
			if c.Name != machineReadyCondition && c.Status == "False" && c.Message != "" {
				reasons = append(reasons, m.Name+": "+c.Message)
			}
		}
	}

	switch {
	case failed && len(reasons) > 0:
		return true, strings.Join(reasons, "; ")
	case failed:
		return true, "the playground entered the FAILED state"
	case p.StateIs(StateDestroying) || p.StateIs(StateDestroyed):
		return true, "the playground is being destroyed"
	}
	return false, ""
}

// FailedInitTasks returns the names of the init tasks that have failed.
func (p *Play) FailedInitTasks() []string {
	return p.initTasks(func(t PlayTask) bool { return t.Status == PlayTaskStatusFailed })
}

// PendingInitTasks returns the names of the init tasks that haven't completed yet.
func (p *Play) PendingInitTasks() []string {
	return p.initTasks(func(t PlayTask) bool { return t.Status != PlayTaskStatusCompleted })
}

func (p *Play) initTasks(match func(PlayTask) bool) []string {
	var names []string
	for _, task := range p.Tasks {
		if task.Init && match(task) {
			names = append(names, task.Name)
		}
	}
	slices.Sort(names)
	return names
}

func (p *Play) IsFailed() bool {
	for _, task := range p.Tasks {
		if task.Status == PlayTaskStatusFailed {
			return true
		}
	}
	return false
}

// HasFailedTask reports whether any non-helper task has failed.
func (p *Play) HasFailedTask() bool {
	for _, task := range p.Tasks {
		if !task.Helper && task.Status == PlayTaskStatusFailed {
			return true
		}
	}
	return false
}

// CountMachines returns the number of machines defined for the play.
func (p *Play) CountMachines() int {
	return len(p.Machines)
}

// CountRunningMachines returns how many of the play's machines currently report
// the RUNNING state in the latest status.
func (p *Play) CountRunningMachines() int {
	count := 0
	for _, m := range p.Machines {
		if p.MachineState(m.Name) == MachineStateRunning {
			count++
		}
	}
	return count
}

// AllMachinesRunning reports whether every machine of the play has reached the
// RUNNING state. It returns false until a status with the full machine list has
// been observed.
func (p *Play) AllMachinesRunning() bool {
	if p.Status == nil || len(p.Machines) == 0 {
		return false
	}
	for _, m := range p.Machines {
		if p.MachineState(m.Name) != MachineStateRunning {
			return false
		}
	}
	return true
}

// MachineReady reports whether the named machine is ready - i.e. the conductor
// observed its "Ready" condition flip to "True" (its sshd accepts connections).
func (p *Play) MachineReady(name string) bool {
	if p.Status == nil {
		return false
	}
	for _, m := range p.Status.Machines {
		if m.Name != name {
			continue
		}
		for _, c := range m.Conditions {
			if c.Name == machineReadyCondition {
				return c.Status == "True"
			}
		}
	}
	return false
}

// CountReadyMachines returns how many of the play's machines currently report
// readiness in the latest status.
func (p *Play) CountReadyMachines() int {
	count := 0
	for _, m := range p.Machines {
		if p.MachineReady(m.Name) {
			count++
		}
	}
	return count
}

// AllMachinesReady reports whether every machine of the play is ready. It returns
// false until a status carrying the readiness conditions has been observed.
func (p *Play) AllMachinesReady() bool {
	if p.Status == nil || len(p.Machines) == 0 {
		return false
	}
	for _, m := range p.Machines {
		if !p.MachineReady(m.Name) {
			return false
		}
	}
	return true
}

func (p *Play) CountInitTasks() int {
	count := 0
	for _, task := range p.Tasks {
		if task.Init {
			count++
		}
	}
	return count
}

func (p *Play) CountCompletedInitTasks() int {
	count := 0
	for _, task := range p.Tasks {
		if task.Init && task.Status == PlayTaskStatusCompleted {
			count++
		}
	}
	return count
}

func (p *Play) IsCompletable() bool {
	for _, task := range p.Tasks {
		if !task.Helper && task.Status != PlayTaskStatusCompleted {
			return false
		}
	}
	return true
}

func (p *Play) CountTasks() int {
	count := 0
	for _, task := range p.Tasks {
		if !task.Helper && !task.Init {
			count++
		}
	}
	return count
}

func (p *Play) CountCompletedTasks() int {
	count := 0
	for _, task := range p.Tasks {
		if !task.Helper && !task.Init && task.Status == PlayTaskStatusCompleted {
			count++
		}
	}
	return count
}

var validPlayIDRegex = regexp.MustCompile(`^[0-9a-f]{24}$`)

func LooksLikePlayID(v string) bool {
	return validPlayIDRegex.MatchString(v)
}

type Machine struct {
	Name       string           `json:"name"`
	Kind       string           `json:"kind,omitempty"` // "bare" for a machine with nothing of the platform inside (no agent)
	Users      []MachineUser    `json:"users"`
	NestedVirt bool             `json:"nestedVirt,omitempty"`
	Kernel     *MachineKernel   `json:"kernel,omitempty"`
	Resources  MachineResources `json:"resources"`
}

// ResolveMachine returns the given machine name if it exists in the playground,
// or defaults to the first machine's name if name is empty.
func (p *Play) ResolveMachine(name string) (string, error) {
	if name == "" {
		return p.Machines[0].Name, nil
	}
	if p.GetMachine(name) == nil {
		return "", fmt.Errorf("machine %q not found in the playground", name)
	}
	return name, nil
}

// ResolveUser returns the given user if it exists on the machine,
// or defaults to the machine's default user (or "root") if user is empty.
func (p *Play) ResolveUser(machine, user string) (string, error) {
	m := p.GetMachine(machine)
	if m == nil {
		return "", fmt.Errorf("machine %q not found in the playground", machine)
	}
	if user == "" {
		if u := m.DefaultUser(); u != nil {
			return u.Name, nil
		}
		return "root", nil
	}
	// (The users of a bare machine are whatever its OS has.)
	if m.Kind != "bare" && !m.HasUser(user) {
		return "", fmt.Errorf("user %q not found in the machine %q", user, machine)
	}
	return user, nil
}

func (m *Machine) DefaultUser() *MachineUser {
	for _, u := range m.Users {
		if u.Default {
			return &u
		}
	}
	return nil
}

func (m *Machine) HasUser(name string) bool {
	if name == "root" {
		// Everyone has root
		return true
	}

	for _, u := range m.Users {
		if u.Name == name {
			return true
		}
	}
	return false
}

type CreatePlayRequest struct {
	Playground              string              `json:"playground"`
	BareVM                  string              `json:"bareVM,omitempty"` // a run of the bare VM instead (on its own, or in the playground it came in)
	Tabs                    []PlaygroundTab     `json:"tabs,omitempty"`
	Networks                []PlaygroundNetwork `json:"networks,omitempty"`
	Machines                []PlaygroundMachine `json:"machines,omitempty"`
	StartupFiles            []StartupFile       `json:"startupFiles,omitempty"`
	InitTasks               map[string]InitTask `json:"initTasks,omitempty"`
	InitConditions          map[string]string   `json:"initConditions,omitempty"`
	SafetyDisclaimerConsent bool                `json:"safetyDisclaimerConsent"`
	AsFreeTierUser          bool                `json:"asFreeTierUser,omitempty"`
}

func (c *Client) CreatePlay(ctx context.Context, req CreatePlayRequest) (*Play, error) {
	body, err := toJSONBody(req)
	if err != nil {
		return nil, err
	}

	var p Play
	return &p, c.PostInto(ctx, "/plays", nil, nil, body, &p)
}

func (c *Client) GetPlay(ctx context.Context, id string) (*Play, error) {
	var p Play
	return &p, c.GetInto(ctx, "/plays/"+id, nil, nil, &p)
}

type ListPlaysQueryParams struct {
	Persistent bool `json:"persistent,omitempty" yaml:"persistent,omitempty"`
}

func (c *Client) ListPlays(ctx context.Context, listPlaysQueryParams ListPlaysQueryParams) ([]*Play, error) {
	var plays []*Play
	query := url.Values{}
	if listPlaysQueryParams.Persistent {
		query.Add("persistent", "true")
	}
	return plays, c.GetInto(ctx, "/plays", query, nil, &plays)
}

// ListAllPlays returns the recent plays merged with the persistent ones,
// deduplicated by ID. Stopped playgrounds are persistent plays, which the API
// only returns when queried with Persistent: true, so callers that need to
// see both running and stopped playgrounds should use this method.
func (c *Client) ListAllPlays(ctx context.Context) ([]*Play, error) {
	recent, err := c.ListPlays(ctx, ListPlaysQueryParams{})
	if err != nil {
		return nil, err
	}

	persistent, err := c.ListPlays(ctx, ListPlaysQueryParams{Persistent: true})
	if err != nil {
		return nil, err
	}

	seen := make(map[string]bool, len(recent))
	plays := make([]*Play, 0, len(recent)+len(persistent))
	for _, p := range recent {
		seen[p.ID] = true
		plays = append(plays, p)
	}
	for _, p := range persistent {
		if !seen[p.ID] {
			seen[p.ID] = true
			plays = append(plays, p)
		}
	}

	return plays, nil
}

func (c *Client) SetPlayTitle(ctx context.Context, id string, title string) (*Play, error) {
	body, err := toJSONBody(map[string]any{"action": "set_title", "title": title})
	if err != nil {
		return nil, err
	}

	var p Play
	return &p, c.PostInto(ctx, "/plays/"+id+"/actions", nil, nil, body, &p)
}

// StopOptions is what a stop of a playground or of one of its machines may
// come with.
type StopOptions struct {
	// How long the guests have to shut down on their own after they are asked
	// to (the power button) before their machines are stopped as they are -
	// in whole seconds. When not set, it's up to the kind of the machine.
	GracePeriod *time.Duration
}

func (c *Client) StopPlay(ctx context.Context, id string, opts StopOptions) (*Play, error) {
	req := map[string]any{"action": "stop"}
	setGracePeriod(req, opts.GracePeriod)

	body, err := toJSONBody(req)
	if err != nil {
		return nil, err
	}

	var p Play
	return &p, c.PostInto(ctx, "/plays/"+id+"/actions", nil, nil, body, &p)
}

func (c *Client) RestartPlay(ctx context.Context, id string) (*Play, error) {
	body, err := toJSONBody(map[string]any{"action": "restart"})
	if err != nil {
		return nil, err
	}

	var p Play
	return &p, c.PostInto(ctx, "/plays/"+id+"/actions", nil, nil, body, &p)
}

func (c *Client) DestroyPlay(ctx context.Context, id string) error {
	body, err := toJSONBody(map[string]any{"action": "destroy"})
	if err != nil {
		return err
	}

	var p Play
	return c.PostInto(ctx, "/plays/"+id+"/actions", nil, nil, body, &p)
}

func (c *Client) PersistPlay(ctx context.Context, id string) error {
	body, err := toJSONBody(map[string]any{"action": "make_persistent"})
	if err != nil {
		return err
	}

	var p Play
	return c.PostInto(ctx, "/plays/"+id+"/actions", nil, nil, body, &p)
}

func (c *Client) SetPlayMaxPlayTime(ctx context.Context, id string, maxPlayTimeMinutes int) (*Play, error) {
	body, err := toJSONBody(map[string]any{
		"action":             "set_max_play_time",
		"maxPlayTimeMinutes": maxPlayTimeMinutes,
	})
	if err != nil {
		return nil, err
	}

	var p Play
	return &p, c.PostInto(ctx, "/plays/"+id+"/actions", nil, nil, body, &p)
}

// BootMachineOptions is what a reboot (or a restart) of a machine may come with.
type BootMachineOptions struct {
	// When not empty, the boot image (one attached to a bare machine) the
	// machine boots off this once, instead of its system disk.
	BootImage string

	// When not empty, changes the Linux Security Module the machine's kernel
	// boots with ("none" turns it off).
	LSM string

	// See StopOptions (a reboot only).
	GracePeriod *time.Duration
}

func (c *Client) RebootPlayMachine(ctx context.Context, id, machine string, opts BootMachineOptions) (*Play, error) {
	return c.bootPlayMachine(ctx, id, "machine.reboot", machine, opts)
}

// ResetPlayMachine restarts a bare machine at once, the way a reset button
// does: its OS isn't asked to shut down (a hung one wouldn't).
func (c *Client) ResetPlayMachine(ctx context.Context, id, machine string) (*Play, error) {
	body, err := toJSONBody(map[string]any{"action": "machine.reset", "machine": machine})
	if err != nil {
		return nil, err
	}

	var p Play
	return &p, c.PostInto(ctx, "/plays/"+id+"/actions", nil, nil, body, &p)
}

func (c *Client) StopPlayMachine(ctx context.Context, id, machine string, opts StopOptions) (*Play, error) {
	req := map[string]any{"action": "machine.stop", "machine": machine}
	setGracePeriod(req, opts.GracePeriod)

	body, err := toJSONBody(req)
	if err != nil {
		return nil, err
	}

	var p Play
	return &p, c.PostInto(ctx, "/plays/"+id+"/actions", nil, nil, body, &p)
}

// RestartPlayMachine starts the stopped machine again.
func (c *Client) RestartPlayMachine(ctx context.Context, id, machine string, opts BootMachineOptions) (*Play, error) {
	return c.bootPlayMachine(ctx, id, "machine.restart", machine, opts)
}

// StartPlayMachineInstaller starts the installer of a bare machine off the boot
// menu on its console - rebooting the machine to get to the menu first, if asked to,
// and with the extra kernel arguments (if any) on the installer's kernel command line.
func (c *Client) StartPlayMachineInstaller(ctx context.Context, id, machine string, reboot bool, kernelArgs string) (*Play, error) {
	req := map[string]any{"action": "machine.installer.start", "machine": machine, "reboot": reboot}
	if kernelArgs != "" {
		req["kernelArgs"] = kernelArgs
	}

	body, err := toJSONBody(req)
	if err != nil {
		return nil, err
	}

	var p Play
	return &p, c.PostInto(ctx, "/plays/"+id+"/actions", nil, nil, body, &p)
}

// GetPlayMachineSSHKey returns the public SSH key the web terminals of a bare
// machine log in with - to be authorized in the machine.
func (c *Client) GetPlayMachineSSHKey(ctx context.Context, id, machine string) (string, error) {
	var resp struct {
		PublicKey string `json:"publicKey"`
	}
	return resp.PublicKey, c.GetInto(ctx, "/plays/"+id+"/machines/"+pathSegment(machine)+"/ssh-key", nil, nil, &resp)
}

// RotatePlayMachineSSHKey gives a bare machine a new SSH key: its terminals log
// in with it at once, and the old one stays valid until it's taken out of the machine.
func (c *Client) RotatePlayMachineSSHKey(ctx context.Context, id, machine string) (*Play, error) {
	body, err := toJSONBody(map[string]any{"action": "machine.ssh-key.rotate", "machine": machine})
	if err != nil {
		return nil, err
	}

	var p Play
	return &p, c.PostInto(ctx, "/plays/"+id+"/actions", nil, nil, body, &p)
}

func (c *Client) ListPlayMachineConsoles(ctx context.Context, id, machine string) ([]string, error) {
	body, err := toJSONBody(map[string]any{"action": "machine.console.list", "machine": machine})
	if err != nil {
		return nil, err
	}

	var resp struct {
		Consoles []string `json:"consoles"`
	}
	if err := c.PostInto(ctx, "/plays/"+id+"/actions", nil, nil, body, &resp); err != nil {
		return nil, err
	}
	return resp.Consoles, nil
}

func (c *Client) ReadPlayMachineConsole(ctx context.Context, id, machine, console string) (string, error) {
	body, err := toJSONBody(map[string]any{
		"action":  "machine.console.read",
		"machine": machine,
		"console": console,
	})
	if err != nil {
		return "", err
	}

	var resp struct {
		Content string `json:"content"`
	}
	if err := c.PostInto(ctx, "/plays/"+id+"/actions", nil, nil, body, &resp); err != nil {
		return "", err
	}
	return resp.Content, nil
}

// Deprecated: Use DestroyPlay instead
func (c *Client) DeletePlay(ctx context.Context, id string) error {
	resp, err := c.Delete(ctx, "/plays/"+id, nil, nil)
	if err != nil {
		return err
	}
	resp.Body.Close()

	return nil
}

type PlayConnHandle struct {
	URL string `json:"url"`
}

func (c *Client) RequestPlayConn(ctx context.Context, id string) (*PlayConnHandle, error) {
	var conn PlayConnHandle
	return &conn, c.PostInto(ctx, "/plays/"+id+"/conns", nil, nil, nil, &conn)
}

// GetPlayTasks returns the merged control-plane + data-plane view of a play's
// tasks. When machines is non-empty, only those machines' tasks are returned.
func (c *Client) GetPlayTasks(ctx context.Context, id string, machines []string) ([]PlayTaskDetails, error) {
	query := url.Values{}
	for _, m := range machines {
		query.Add("machine", m)
	}

	var tasks []PlayTaskDetails
	return tasks, c.GetInto(ctx, "/plays/"+id+"/tasks", query, nil, &tasks)
}

type PortAccess string

const (
	PortAccessPublic  PortAccess = "public"
	PortAccessPrivate PortAccess = "private"
)

type StartTunnelRequest struct {
	Machine          string     `json:"machine"`
	Port             int        `json:"port"`
	Access           PortAccess `json:"access"`
	GenerateLoginURL bool       `json:"generateLoginUrl"`
	SSHUser          string     `json:"sshUser"`
	SSHPubKey        string     `json:"sshPubKey"`
}

type StartTunnelResponse struct {
	URL      string `json:"url"`
	LoginURL string `json:"loginUrl"`
}

// StartTunnel asks the server for a tunnel into the machine. It does not retry:
// waiting out a machine that isn't up yet is the caller's job (see
// portforward.StartTunnel), and a retry loop here only multiplied with the
// caller's own.
func (c *Client) StartTunnel(ctx context.Context, id string, req StartTunnelRequest) (*StartTunnelResponse, error) {
	body, err := toJSONBody(req)
	if err != nil {
		return nil, err
	}

	var resp StartTunnelResponse
	if err := c.PostInto(ctx, "/plays/"+id+"/tunnels", nil, nil, body, &resp); err != nil {
		return nil, err
	}

	return &resp, nil
}

type StartRelayRequest struct {
	Machine   string `json:"machine"`
	Port      int    `json:"port"`
	SSHUser   string `json:"sshUser,omitempty"`
	SSHPubKey string `json:"sshPubKey,omitempty"`
}

type StartRelayResponse struct {
	URL   string `json:"url"`
	Token string `json:"token"`
}

// StartRelay asks the server for a relay to the machine's port: every WebSocket
// connection to its URL (made with its token) is a connection to the port. The
// SSH key, if any, gets authorized in the machine first (not in a bare one).
// Like StartTunnel, it does not retry.
func (c *Client) StartRelay(ctx context.Context, id string, req StartRelayRequest) (*StartRelayResponse, error) {
	body, err := toJSONBody(req)
	if err != nil {
		return nil, err
	}

	var resp StartRelayResponse
	if err := c.PostInto(ctx, "/plays/"+id+"/relays", nil, nil, body, &resp); err != nil {
		return nil, err
	}

	return &resp, nil
}

// bootPlayMachine reboots the machine, or starts the stopped one again (action).
func (c *Client) bootPlayMachine(ctx context.Context, id, action, machine string, opts BootMachineOptions) (*Play, error) {
	req := map[string]any{"action": action, "machine": machine}
	if opts.BootImage != "" {
		req["bootImage"] = opts.BootImage
	}
	if opts.LSM != "" {
		req["lsm"] = opts.LSM
	}
	setGracePeriod(req, opts.GracePeriod)

	body, err := toJSONBody(req)
	if err != nil {
		return nil, err
	}

	var p Play
	return &p, c.PostInto(ctx, "/plays/"+id+"/actions", nil, nil, body, &p)
}

func setGracePeriod(req map[string]any, grace *time.Duration) {
	if grace != nil {
		req["gracePeriod"] = int(grace.Seconds())
	}
}
