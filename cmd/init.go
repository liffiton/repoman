package cmd

import (
	"errors"
	"fmt"
	"os"
	"sort"

	"github.com/liffiton/repoman/internal/api"
	"github.com/liffiton/repoman/internal/config"
	"github.com/liffiton/repoman/internal/ui"
	"github.com/pterm/pterm"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(initCmd)
}

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Initialize a new Repoman workspace in the current directory",
	RunE: func(cmd *cobra.Command, args []string) error {
		ui.PrintHeader("Initialize Current Directory")
		pterm.Println()

		if err := requireAuth(); err != nil {
			return err
		}

		// Check for existing workspace
		if root, err := config.FindWorkspaceRoot(); err == nil {
			curr, _ := os.Getwd()
			var msg string
			if root == curr {
				msg = "Current directory is already a Repoman workspace. Overwrite?"
			} else {
				ui.Warning.Printf("Found existing Repoman workspace at %s.\n", pterm.Bold.Sprint(root))
				msg = "Create a nested workspace here?"
			}

			result, _ := pterm.DefaultInteractiveConfirm.WithDefaultText(msg).WithDefaultValue(false).Show()
			if !result {
				return nil
			}
		}

		client, err := api.NewClient(cfg.GetBaseURL(), cfg.APIKey)
		if err != nil {
			return err
		}

		// 1. Select Course
		courses, err := client.GetCourses()
		if err != nil {
			return fmt.Errorf("failed to fetch courses: %w", err)
		}

		if len(courses) == 0 {
			return errors.New("no courses found")
		}

		// List active courses first, then archived ones, marked as such.
		sort.SliceStable(courses, func(i, j int) bool {
			return !courses[i].Archived && courses[j].Archived
		})
		selectedCourse, err := ui.SelectOne("Select a course", courses, func(c api.Course) (name, id string) {
			if c.Archived {
				return c.Name + " (archived)", c.ID
			}
			return c.Name, c.ID
		})
		if err != nil {
			return err
		}

		// 2. Select Assignment
		assignments, err := client.GetAssignments(selectedCourse.ID)
		if err != nil {
			return fmt.Errorf("failed to fetch assignments: %w", err)
		}

		if len(assignments) == 0 {
			return errors.New("no assignments found for this course")
		}

		selectedAssignment, err := ui.SelectOne("Select an assignment", assignments, func(a api.Assignment) (name, id string) {
			return a.Name, a.ID
		})
		if err != nil {
			return err
		}

		// 3. Save Workspace Config
		wcfg := &config.WorkspaceConfig{
			CourseID:       selectedCourse.ID,
			CourseName:     selectedCourse.Name,
			AssignmentID:   selectedAssignment.ID,
			AssignmentName: selectedAssignment.Name,
		}

		if err := wcfg.SaveWorkspace(); err != nil {
			return fmt.Errorf("failed to save workspace config: %w", err)
		}

		ui.Success.Print("Current directory initialized ")
		fmt.Println("for " + pterm.Bold.Sprintf("%s - %s", selectedCourse.Name, selectedAssignment.Name))
		return nil
	},
}
