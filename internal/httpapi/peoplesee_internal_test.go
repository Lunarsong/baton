package httpapi

import (
	"strings"
	"testing"

	"baton/internal/workflow"
)

// TestPeopleSeeProjects (R457, R459): the guide at /agents, the API's
// description and session.start's arc guide each say once, in the one
// sentence, that people see an arc as a Project and a smaller arc as an
// effort.
func TestPeopleSeeProjects(t *testing.T) {
	for name, text := range map[string]string{
		"the guide at /agents":  agentsMarkdown("https://baton.example", &cliDir{none: "No builds."}),
		"the API's description": Config().Info.Description,
		"workflow.ArcGuide":     workflow.ArcGuide,
	} {
		if n := strings.Count(text, workflow.PeopleSeeProjects); n != 1 {
			t.Errorf("%s says that people see a Project %d times, want once", name, n)
		}
	}
}

// TestAgentsGuideSaysShape (BAT-D32): the guide at /agents says once who
// makes a project's Shape this, and that agents_may_shape lets an agent at
// the arcs permission's edit level make it.
func TestAgentsGuideSaysShape(t *testing.T) {
	text := agentsMarkdown("https://baton.example", &cliDir{none: "No builds."})
	if n := strings.Count(text, workflow.AgentsShapeGuide); n != 1 || !strings.Contains(workflow.AgentsShapeGuide, "agents_may_shape") {
		t.Errorf("the guide at /agents says Shape this %d times, want once: %q", n, workflow.AgentsShapeGuide)
	}
}
