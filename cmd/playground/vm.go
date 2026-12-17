package playground

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/briandowns/spinner"
	"github.com/spf13/cobra"

	"github.com/iximiuz/labctl/api"
	"github.com/iximiuz/labctl/internal/browser"
	"github.com/iximiuz/labctl/internal/completion"
	"github.com/iximiuz/labctl/internal/labcli"
)

// NewVMCommand is the command of the user's bare VMs. It lives next to the
// playground commands: a run of a VM is a play, stopped (and its machine
// operated on) as any other.
func NewVMCommand(cli labcli.CLI) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "vm <list|images|create|start|stop|update|clone|delete> [vm-id]",
		Aliases: []string{"vms", "bare-vm", "bare-vms"},
		Short:   "List, create, start, and stop bare VMs (firmware-booted VMs with nothing of the platform inside)",
	}

	cmd.AddCommand(
		newVMListCommand(cli),
		newVMImagesCommand(cli),
		newVMCreateCommand(cli),
		newVMStartCommand(cli),
		newVMStopCommand(cli),
		newVMUpdateCommand(cli),
		newVMCloneCommand(cli),
		newVMDeleteCommand(cli),
	)

	return cmd
}

func newVMListCommand(cli labcli.CLI) *cobra.Command {
	var opts listOptions

	cmd := &cobra.Command{
		Use:     "list [flags]",
		Aliases: []string{"ls"},
		Short:   "List your bare VMs",
		PreRunE: func(cmd *cobra.Command, args []string) error {
			return opts.validate()
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return labcli.WrapStatusError(runListVMs(cmd.Context(), cli, &opts))
		},
	}

	flags := cmd.Flags()

	flags.BoolVarP(
		&opts.quiet,
		"quiet",
		"q",
		false,
		`Only print VM IDs`,
	)
	flags.StringVarP(
		&opts.output,
		"output",
		"o",
		"table",
		`Output format: table, json (the whole VMs, their drives included)`,
	)

	return cmd
}

func runListVMs(ctx context.Context, cli labcli.CLI, opts *listOptions) error {
	vms, err := cli.Client().ListBareVMs(ctx)
	if err != nil {
		return fmt.Errorf("couldn't list bare VMs: %w", err)
	}

	if opts.quiet {
		for _, vm := range vms {
			cli.PrintOut("%s\n", vm.ID)
		}
		return nil
	}

	printer := labcli.NewJSONPrinter[*api.BareVM, []*api.BareVM](cli.OutputStream())
	if opts.output == "table" {
		printer = labcli.NewSliceTablePrinter(
			cli.OutputStream(),
			[]string{"VM ID", "TITLE", "IMAGE", "RESOURCES", "STATUS", "LINK"},
			func(vm *api.BareVM) []string {
				return []string{vm.ID, vm.Title, vm.Image, vmResources(vm), vmStatus(vm), vmPageURL(cli, vm)}
			},
		)
	}
	defer printer.Flush()

	return printer.Print(vms)
}

func newVMImagesCommand(cli labcli.CLI) *cobra.Command {
	return &cobra.Command{
		Use:   "images",
		Short: "List the images a bare VM can be created with (installers and system disk images)",
		RunE: func(cmd *cobra.Command, args []string) error {
			return labcli.WrapStatusError(runListVMImages(cmd.Context(), cli))
		},
	}
}

func runListVMImages(ctx context.Context, cli labcli.CLI) error {
	images, err := cli.Client().ListBareVMImages(ctx)
	if err != nil {
		return fmt.Errorf("couldn't list bare VM images: %w", err)
	}

	printer := labcli.NewSliceTablePrinter(
		cli.OutputStream(),
		[]string{"NAME", "TITLE", "KIND", "NEEDS HELPER"},
		func(image *api.BareVMImage) []string {
			helper := ""
			if image.NeedsHelper {
				helper = "yes"
			}
			return []string{image.Name, image.Title, image.Kind, helper}
		},
	)
	defer printer.Flush()

	return printer.Print(images)
}

func newVMCreateCommand(cli labcli.CLI) *cobra.Command {
	var (
		req   api.CreateBareVMRequest
		quiet bool
	)

	cmd := &cobra.Command{
		Use:               "create [flags] <image>",
		Short:             `Create a bare VM with an installer or a system disk image (see "labctl vm images")`,
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completion.BareVMImages(cli),
		RunE: func(cmd *cobra.Command, args []string) error {
			cli.SetQuiet(quiet)

			req.Image = args[0]

			return labcli.WrapStatusError(runCreateVM(cmd.Context(), cli, req))
		},
	}

	flags := cmd.Flags()

	flags.StringVar(
		&req.Title,
		"title",
		"",
		`Title of the VM (default: the image's title + " VM")`,
	)
	flags.IntVar(
		&req.CPUCount,
		"cpu-count",
		2,
		`Number of vCPUs`,
	)
	flags.StringVar(
		&req.RAMSize,
		"ram-size",
		"2GiB",
		`RAM size`,
	)
	flags.StringVar(
		&req.DiskSize,
		"disk-size",
		"",
		`Size of the system disk, e.g. "40GiB" (default: the one the image's system needs, or 20GiB)`,
	)
	flags.BoolVar(
		&req.NestedVirt,
		"nested-virt",
		false,
		`Let the VM run VMs of its own (exposes /dev/kvm in the guest)`,
	)
	flags.StringVar(
		&req.PlaygroundName,
		"playground-name",
		"",
		`Name of the playground the VM comes in, next to a helper machine - for the images that need one`,
	)
	flags.BoolVarP(
		&quiet,
		"quiet",
		"q",
		false,
		`Only print the VM's ID`,
	)

	return cmd
}

func runCreateVM(ctx context.Context, cli labcli.CLI, req api.CreateBareVMRequest) error {
	vm, err := cli.Client().CreateBareVM(ctx, req)
	if err != nil {
		return fmt.Errorf("couldn't create the VM: %w", err)
	}

	printVM(cli, vm, "created")
	return nil
}

func newVMStartCommand(cli labcli.CLI) *cobra.Command {
	var open, quiet bool

	cmd := &cobra.Command{
		Use:               "start [flags] <vm-id>",
		Short:             "Start a bare VM - on its own, or in the playground it came in",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completion.BareVMs(cli),
		RunE: func(cmd *cobra.Command, args []string) error {
			cli.SetQuiet(quiet)

			return labcli.WrapStatusError(runStartVM(cmd.Context(), cli, args[0], open))
		},
	}

	flags := cmd.Flags()

	flags.BoolVarP(
		&open,
		"open",
		"o",
		false,
		`Open the page of the VM's run in a browser (its serial console is there)`,
	)
	flags.BoolVarP(
		&quiet,
		"quiet",
		"q",
		false,
		`Only print the ID of the VM's run (a playground run)`,
	)

	return cmd
}

func runStartVM(ctx context.Context, cli labcli.CLI, id string, open bool) error {
	play, err := cli.Client().CreatePlay(ctx, api.CreatePlayRequest{BareVM: id})
	if err != nil {
		return fmt.Errorf("couldn't start the VM: %w", err)
	}

	cli.PrintAux("Bare VM %s started in playground run %s: %s\n", id, play.ID, play.PageURL)

	if open {
		browser.OpenWithFallbackMessage(cli, play.PageURL)
	}

	playConn := api.NewPlayConn(ctx, play, cli.Client(), cli.Config().WebSocketOrigin())
	if err := playConn.Start(); err != nil {
		return fmt.Errorf("couldn't start play connection: %w", err)
	}
	defer playConn.Close()

	spin := spinner.New(spinner.CharSets[38], 300*time.Millisecond)
	spin.Writer = cli.AuxStream()
	if err := playConn.WaitMachinesRunning(startPlaygroundTimeout, spin); err != nil {
		return fmt.Errorf("couldn't wait for the VM to start: %w", err)
	}

	cli.PrintOut("%s\n", play.ID)
	return nil
}

func newVMStopCommand(cli labcli.CLI) *cobra.Command {
	var opts stopOptions

	cmd := &cobra.Command{
		Use:               "stop [flags] <vm-id>",
		Short:             "Stop a running bare VM (the playground run it's in), keeping what's on its disks",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completion.BareVMs(cli),
		RunE: func(cmd *cobra.Command, args []string) error {
			cli.SetQuiet(opts.quiet)

			return labcli.WrapStatusError(runStopVM(cmd.Context(), cli, args[0], &opts, gracePeriod(cmd, &opts.grace)))
		},
	}

	addGracePeriodFlag(cmd, &opts.grace)

	cmd.Flags().BoolVarP(
		&opts.quiet,
		"quiet",
		"q",
		false,
		`Do not print any diagnostic messages`,
	)

	return cmd
}

func runStopVM(ctx context.Context, cli labcli.CLI, id string, opts *stopOptions, grace *time.Duration) error {
	vm, err := cli.Client().GetBareVM(ctx, id)
	if err != nil {
		return fmt.Errorf("couldn't get the VM: %w", err)
	}

	if vm.Play == "" {
		return fmt.Errorf("the VM is not running")
	}

	opts.playID = vm.Play
	return runStopPlayground(ctx, cli, opts, grace)
}

func newVMUpdateCommand(cli labcli.CLI) *cobra.Command {
	var (
		title     string
		bootImage string
		drives    []string
		quiet     bool
	)

	cmd := &cobra.Command{
		Use:   "update [flags] <vm-id>",
		Short: "Change the title of a bare VM, the boot image it boots off next, or its drives",
		Long: `Change the title of a bare VM, the boot image it boots off on its next start, or - of a VM
that is not running - its drives.

The --drives flag lists all the drives of the VM, in the order the VM sees them in, its system
disk first. A drive is one of:
  N            the VM's drive N, as it is (0 is its system disk - see "labctl vm list -o json")
  disk:SIZE    a new blank disk
  image:NAME   a boot image (see "labctl vm images")
A drive left out of the list is removed - a disk, with all that is on it.`,
		Example: `  # Attach a boot image to a VM with one disk, and boot it off the image on its next start
  labctl vm update <vm-id> --drives 0,image:debian-13 --boot-image debian-13

  # Add a 10GiB disk to a VM with a disk and a boot image
  labctl vm update <vm-id> --drives 0,1,disk:10GiB

  # Make the second disk the system disk (the one that was is a disk like any other then)
  labctl vm update <vm-id> --drives 1,0`,
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completion.BareVMs(cli),
		RunE: func(cmd *cobra.Command, args []string) error {
			cli.SetQuiet(quiet)

			req := api.UpdateBareVMRequest{Title: title}
			if cmd.Flags().Changed("boot-image") {
				req.BootImage = &bootImage
			}

			return labcli.WrapStatusError(runUpdateVM(cmd.Context(), cli, args[0], req, drives))
		},
	}

	flags := cmd.Flags()

	flags.StringVar(
		&title,
		"title",
		"",
		`New title of the VM`,
	)
	flags.StringVar(
		&bootImage,
		"boot-image",
		"",
		`Boot image (one of the VM's drives) to boot the VM off on its next start, instead of its disk ("" for none)`,
	)
	flags.StringSliceVar(
		&drives,
		"drives",
		nil,
		`All the drives of the VM, in order: N (the VM's drive N), disk:SIZE (a new blank disk), image:NAME (a boot image)`,
	)
	flags.BoolVarP(
		&quiet,
		"quiet",
		"q",
		false,
		`Only print the VM's ID`,
	)

	return cmd
}

func runUpdateVM(ctx context.Context, cli labcli.CLI, id string, req api.UpdateBareVMRequest, drives []string) error {
	// (The server takes all the drives - the ones the VM has, as they came.)
	if len(drives) > 0 {
		vm, err := cli.Client().GetBareVM(ctx, id)
		if err != nil {
			return fmt.Errorf("couldn't get the VM: %w", err)
		}

		if req.Drives, err = vmDrives(vm.Drives, drives); err != nil {
			return err
		}
	}

	vm, err := cli.Client().UpdateBareVM(ctx, id, req)
	if err != nil {
		return fmt.Errorf("couldn't update the VM: %w", err)
	}

	printVM(cli, vm, "updated")
	return nil
}

func newVMCloneCommand(cli labcli.CLI) *cobra.Command {
	var quiet bool

	cmd := &cobra.Command{
		Use:               "clone [flags] <vm-id>",
		Short:             "Clone a bare VM that is not running: another VM with a copy of its disks",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completion.BareVMs(cli),
		RunE: func(cmd *cobra.Command, args []string) error {
			cli.SetQuiet(quiet)

			return labcli.WrapStatusError(runCloneVM(cmd.Context(), cli, args[0]))
		},
	}

	cmd.Flags().BoolVarP(
		&quiet,
		"quiet",
		"q",
		false,
		`Only print the clone's ID`,
	)

	return cmd
}

func runCloneVM(ctx context.Context, cli labcli.CLI, id string) error {
	vm, err := cli.Client().CloneBareVM(ctx, id)
	if err != nil {
		return fmt.Errorf("couldn't clone the VM: %w", err)
	}

	printVM(cli, vm, "created")
	return nil
}

func newVMDeleteCommand(cli labcli.CLI) *cobra.Command {
	var force bool

	cmd := &cobra.Command{
		Use:               "delete [flags] <vm-id>",
		Aliases:           []string{"rm"},
		Short:             "Delete a bare VM that is not running, with all that is on its disks",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completion.BareVMs(cli),
		RunE: func(cmd *cobra.Command, args []string) error {
			return labcli.WrapStatusError(runDeleteVM(cmd.Context(), cli, args[0], force))
		},
	}

	cmd.Flags().BoolVarP(
		&force,
		"force",
		"f",
		false,
		`Delete without confirmation - even a VM that is running on its own (it's destroyed without being stopped)`,
	)

	return cmd
}

func runDeleteVM(ctx context.Context, cli labcli.CLI, id string, force bool) error {
	if !force {
		vm, err := cli.Client().GetBareVM(ctx, id)
		if err != nil {
			return fmt.Errorf("couldn't get the VM: %w", err)
		}

		cli.PrintAux("Deleting bare VM %q, with all that is on its disks...\n", vm.Title)
		if vm.HomePlayground != "" {
			cli.PrintAux("The playground it came in (%s) is deleted with it, along with its stopped runs.\n", vm.HomePlayground)
		}

		if !cli.Confirm(
			"This action is irreversible. Are you sure?",
			"Yes", "No",
		) {
			return labcli.NewStatusError(0, "Glad you changed your mind!")
		}
	}

	if err := cli.Client().DeleteBareVM(ctx, id, force); err != nil {
		return fmt.Errorf("couldn't delete the VM: %w", err)
	}

	cli.PrintAux("Bare VM deleted.\n")
	return nil
}

// printVM prints the ID of the VM - and, for humans, what's become of it, and its page.
func printVM(cli labcli.CLI, vm *api.BareVM, what string) {
	cli.PrintAux("Bare VM %q %s: %s\n", vm.Title, what, vmPageURL(cli, vm))
	cli.PrintOut("%s\n", vm.ID)
}

// vmDrives makes the drives of a VM of the --drives list (see newVMUpdateCommand).
func vmDrives(current []api.BareVMDrive, specs []string) ([]api.BareVMDrive, error) {
	drives := make([]api.BareVMDrive, len(specs))
	for i, spec := range specs {
		switch kind, value, _ := strings.Cut(spec, ":"); kind {
		case "disk":
			drives[i] = api.BareVMDrive{Size: value}
		case "image":
			drives[i] = api.BareVMDrive{Source: value}
		default:
			n, err := strconv.Atoi(spec)
			if err != nil || n < 0 || n >= len(current) {
				return nil, fmt.Errorf("invalid drive %q (expected N - the number of one of the VM's %d drives, disk:SIZE, or image:NAME)", spec, len(current))
			}
			drives[i] = current[n]
			drives[i].Mount = ""
		}
	}

	// (The drives are mounted by their order: the first one is the system disk.)
	drives[0].Mount = "/"

	return drives, nil
}

func vmPageURL(cli labcli.CLI, vm *api.BareVM) string {
	return cli.Config().BaseURL + "/bare-vms/" + vm.ID
}

func vmResources(vm *api.BareVM) string {
	return fmt.Sprintf("%d vCPU, %s RAM, %s disk", vm.CPUCount, vm.RAMSize, vm.Drives[0].Size)
}

// vmStatus tells whether the VM is running, and where - or whether there is
// anything of it to start (nothing is kept until its first paid run is stopped).
func vmStatus(vm *api.BareVM) string {
	switch {
	case vm.Playground != "":
		return "RUNNING in " + vm.Playground
	case vm.Play != "":
		return "RUNNING"
	case slices.ContainsFunc(vm.Drives, func(d api.BareVMDrive) bool { return d.Snapshot != nil }):
		return "STOPPED"
	default:
		return "NOT STARTED"
	}
}
