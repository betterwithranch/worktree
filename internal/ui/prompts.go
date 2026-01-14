package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"
)

// Theme colors for the prompts
var (
	primaryColor   = lipgloss.Color("99")  // Purple
	successColor   = lipgloss.Color("42")  // Green
	warningColor   = lipgloss.Color("214") // Orange
	errorColor     = lipgloss.Color("196") // Red
	subtleColor    = lipgloss.Color("241") // Gray
	highlightColor = lipgloss.Color("39")  // Cyan
)

// Prompter handles interactive user prompts
type Prompter struct {
	accessible bool // Enable accessible mode (no fancy styling)
}

// NewPrompter creates a new prompter
func NewPrompter(accessible bool) *Prompter {
	return &Prompter{
		accessible: accessible,
	}
}

// BranchSelection represents a branch with display info
type BranchSelection struct {
	Name      string
	IsLocal   bool
	IsRemote  bool
	IsCurrent bool
}

// PromptBranch prompts for branch selection with existing branches
func (p *Prompter) PromptBranch(branches []BranchSelection, defaultBranch string) (string, bool, error) {
	var selectedBranch string

	// Build options from branches
	options := make([]huh.Option[string], 0, len(branches)+1)

	// Add "create new branch" option first
	options = append(options, huh.NewOption("+ Create new branch", "__new__"))

	// Add existing branches
	for _, b := range branches {
		label := b.Name
		if b.IsCurrent {
			label += " (current)"
		} else if b.IsLocal && !b.IsRemote {
			label += " (local)"
		} else if b.IsRemote && !b.IsLocal {
			label += " (remote)"
		}
		options = append(options, huh.NewOption(label, b.Name))
	}

	// Find default option
	defaultOption := "__new__"
	if defaultBranch != "" {
		for _, b := range branches {
			if b.Name == defaultBranch {
				defaultOption = defaultBranch
				break
			}
		}
	}

	selectForm := huh.NewForm(
		huh.NewGroup(
			huh.NewSelect[string]().
				Title("Select a branch").
				Description("Choose an existing branch or create a new one").
				Options(options...).
				Value(&selectedBranch),
		),
	).WithAccessible(p.accessible)

	// Set default value
	if defaultOption != "__new__" {
		selectedBranch = defaultOption
	}

	if err := selectForm.Run(); err != nil {
		return "", false, err
	}

	if selectedBranch == "__new__" {
		// Prompt for new branch name
		var newBranchName string
		inputForm := huh.NewForm(
			huh.NewGroup(
				huh.NewInput().
					Title("New branch name").
					Description("Enter a name for the new branch").
					Placeholder("feature/my-feature").
					Value(&newBranchName).
					Validate(func(s string) error {
						if strings.TrimSpace(s) == "" {
							return fmt.Errorf("branch name cannot be empty")
						}
						if strings.Contains(s, " ") {
							return fmt.Errorf("branch name cannot contain spaces")
						}
						return nil
					}),
			),
		).WithAccessible(p.accessible)

		if err := inputForm.Run(); err != nil {
			return "", false, err
		}
		return strings.TrimSpace(newBranchName), true, nil
	}

	return selectedBranch, false, nil
}

// PromptWorktreeID prompts for worktree ID selection
func (p *Prompter) PromptWorktreeID(suggestion int, usedIDs []int, maxID int) (int, error) {
	var selectedID int

	// Build available IDs
	usedMap := make(map[int]bool)
	for _, id := range usedIDs {
		usedMap[id] = true
	}

	// Create input with validation
	form := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("Worktree ID").
				Description(fmt.Sprintf("Enter a unique ID (1-%d)", maxID)).
				Placeholder(fmt.Sprintf("%d", suggestion)).
				Validate(func(s string) error {
					if s == "" {
						return nil // Will use suggestion
					}
					var id int
					if _, err := fmt.Sscanf(s, "%d", &id); err != nil {
						return fmt.Errorf("must be a number")
					}
					if id < 1 || id > maxID {
						return fmt.Errorf("ID must be between 1 and %d", maxID)
					}
					if usedMap[id] {
						return fmt.Errorf("ID %d is already in use", id)
					}
					return nil
				}).
				Value(new(string)),
		),
	).WithAccessible(p.accessible)

	// Store value reference
	var inputValue string
	form = huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("Worktree ID").
				Description(fmt.Sprintf("Enter a unique ID (1-%d), or press Enter for %d", maxID, suggestion)).
				Placeholder(fmt.Sprintf("%d", suggestion)).
				Validate(func(s string) error {
					if s == "" {
						return nil // Will use suggestion
					}
					var id int
					if _, err := fmt.Sscanf(s, "%d", &id); err != nil {
						return fmt.Errorf("must be a number")
					}
					if id < 1 || id > maxID {
						return fmt.Errorf("ID must be between 1 and %d", maxID)
					}
					if usedMap[id] {
						return fmt.Errorf("ID %d is already in use", id)
					}
					return nil
				}).
				Value(&inputValue),
		),
	).WithAccessible(p.accessible)

	if err := form.Run(); err != nil {
		return 0, err
	}

	if inputValue == "" {
		selectedID = suggestion
	} else {
		fmt.Sscanf(inputValue, "%d", &selectedID)
	}

	return selectedID, nil
}

// PromptDirectory prompts for worktree directory path
func (p *Prompter) PromptDirectory(suggestion string) (string, error) {
	var directory string

	form := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("Worktree directory").
				Description("Enter the path for the new worktree").
				Placeholder(suggestion).
				Validate(func(s string) error {
					if s == "" {
						return nil // Will use suggestion
					}
					// Basic validation - path shouldn't be empty after trim
					if strings.TrimSpace(s) == "" {
						return fmt.Errorf("directory cannot be empty")
					}
					return nil
				}).
				Value(&directory),
		),
	).WithAccessible(p.accessible)

	if err := form.Run(); err != nil {
		return "", err
	}

	if directory == "" {
		return suggestion, nil
	}

	// Clean up the path
	directory = strings.TrimSpace(directory)
	if !filepath.IsAbs(directory) {
		// Make relative paths relative to current directory
		directory = filepath.Clean(directory)
	}

	return directory, nil
}

// PromptConfirm prompts for yes/no confirmation
func (p *Prompter) PromptConfirm(title, description string, defaultYes bool) (bool, error) {
	var confirmed bool
	confirmed = defaultYes

	form := huh.NewForm(
		huh.NewGroup(
			huh.NewConfirm().
				Title(title).
				Description(description).
				Affirmative("Yes").
				Negative("No").
				Value(&confirmed),
		),
	).WithAccessible(p.accessible)

	if err := form.Run(); err != nil {
		return false, err
	}

	return confirmed, nil
}

// PromptSelect prompts for selecting from a list of options
func (p *Prompter) PromptSelect(title, description string, options []string) (string, error) {
	var selected string

	huhOptions := make([]huh.Option[string], len(options))
	for i, opt := range options {
		huhOptions[i] = huh.NewOption(opt, opt)
	}

	form := huh.NewForm(
		huh.NewGroup(
			huh.NewSelect[string]().
				Title(title).
				Description(description).
				Options(huhOptions...).
				Value(&selected),
		),
	).WithAccessible(p.accessible)

	if err := form.Run(); err != nil {
		return "", err
	}

	return selected, nil
}

// PromptMultiSelect prompts for selecting multiple items from a list
func (p *Prompter) PromptMultiSelect(title, description string, options []string) ([]string, error) {
	var selected []string

	huhOptions := make([]huh.Option[string], len(options))
	for i, opt := range options {
		huhOptions[i] = huh.NewOption(opt, opt)
	}

	form := huh.NewForm(
		huh.NewGroup(
			huh.NewMultiSelect[string]().
				Title(title).
				Description(description).
				Options(huhOptions...).
				Value(&selected),
		),
	).WithAccessible(p.accessible)

	if err := form.Run(); err != nil {
		return nil, err
	}

	return selected, nil
}

// PromptString prompts for a string input
func (p *Prompter) PromptString(title, description, placeholder string, validate func(string) error) (string, error) {
	var value string

	input := huh.NewInput().
		Title(title).
		Description(description).
		Placeholder(placeholder).
		Value(&value)

	if validate != nil {
		input = input.Validate(validate)
	}

	form := huh.NewForm(
		huh.NewGroup(input),
	).WithAccessible(p.accessible)

	if err := form.Run(); err != nil {
		return "", err
	}

	return strings.TrimSpace(value), nil
}

// ProgressSpinner represents a spinner for long operations
type ProgressSpinner struct {
	title   string
	visible bool
}

// NewProgressSpinner creates a new progress spinner
func NewProgressSpinner(title string) *ProgressSpinner {
	return &ProgressSpinner{
		title:   title,
		visible: true,
	}
}

// Start starts the spinner display
func (s *ProgressSpinner) Start() {
	fmt.Printf("  %s %s...", spinnerChar(), s.title)
}

// Success completes the spinner with success
func (s *ProgressSpinner) Success(message string) {
	fmt.Printf("\r  %s %s\n", successMark(), message)
}

// Fail completes the spinner with failure
func (s *ProgressSpinner) Fail(message string) {
	fmt.Printf("\r  %s %s\n", failMark(), message)
}

// Update updates the spinner message
func (s *ProgressSpinner) Update(message string) {
	s.title = message
	fmt.Printf("\r  %s %s...", spinnerChar(), s.title)
}

func spinnerChar() string {
	return lipgloss.NewStyle().Foreground(highlightColor).Render("◐")
}

func successMark() string {
	return lipgloss.NewStyle().Foreground(successColor).Render("✓")
}

func failMark() string {
	return lipgloss.NewStyle().Foreground(errorColor).Render("✗")
}

// StepProgress tracks progress through a series of steps
type StepProgress struct {
	steps       []string
	currentStep int
	total       int
}

// NewStepProgress creates a new step progress tracker
func NewStepProgress(steps []string) *StepProgress {
	return &StepProgress{
		steps:       steps,
		currentStep: 0,
		total:       len(steps),
	}
}

// StartStep starts displaying a step
func (sp *StepProgress) StartStep(index int) {
	if index >= 0 && index < sp.total {
		sp.currentStep = index
		fmt.Printf("  [%d/%d] %s...", index+1, sp.total, sp.steps[index])
	}
}

// CompleteStep marks the current step as complete
func (sp *StepProgress) CompleteStep() {
	fmt.Printf(" %s\n", lipgloss.NewStyle().Foreground(successColor).Render("done"))
}

// FailStep marks the current step as failed
func (sp *StepProgress) FailStep(err error) {
	fmt.Printf(" %s\n", lipgloss.NewStyle().Foreground(errorColor).Render("failed"))
	if err != nil {
		fmt.Printf("       %s\n", lipgloss.NewStyle().Foreground(errorColor).Render(err.Error()))
	}
}

// SkipStep marks the current step as skipped
func (sp *StepProgress) SkipStep(reason string) {
	fmt.Printf(" %s\n", lipgloss.NewStyle().Foreground(warningColor).Render("skipped"))
	if reason != "" {
		fmt.Printf("       %s\n", lipgloss.NewStyle().Foreground(subtleColor).Render(reason))
	}
}

// SummaryBox displays a summary box with key-value pairs
type SummaryBox struct {
	title string
	items []summaryItem
}

type summaryItem struct {
	key   string
	value string
}

// NewSummaryBox creates a new summary box
func NewSummaryBox(title string) *SummaryBox {
	return &SummaryBox{
		title: title,
		items: []summaryItem{},
	}
}

// AddItem adds an item to the summary
func (sb *SummaryBox) AddItem(key, value string) {
	sb.items = append(sb.items, summaryItem{key: key, value: value})
}

// Render displays the summary box
func (sb *SummaryBox) Render() {
	// Calculate max key width
	maxKeyWidth := 0
	for _, item := range sb.items {
		if len(item.key) > maxKeyWidth {
			maxKeyWidth = len(item.key)
		}
	}

	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(highlightColor)
	keyStyle := lipgloss.NewStyle().Foreground(subtleColor)
	valueStyle := lipgloss.NewStyle().Bold(true)

	fmt.Println()
	fmt.Println(titleStyle.Render(sb.title))
	fmt.Println(strings.Repeat("─", maxKeyWidth+15))

	for _, item := range sb.items {
		padding := strings.Repeat(" ", maxKeyWidth-len(item.key))
		fmt.Printf("  %s%s: %s\n", keyStyle.Render(item.key), padding, valueStyle.Render(item.value))
	}
	fmt.Println()
}
