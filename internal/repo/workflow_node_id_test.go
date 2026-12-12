package repo

import (
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestPublishWorkflowRejectsOverlongNodeID(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.PutSandbox(domain.SandboxProfile{ID: "node-id-native", Name: "Native", Driver: "native"}); err != nil {
		t.Fatal(err)
	}

	workflow := func(id, nodeID string) domain.WorkflowDefinition {
		return domain.WorkflowDefinition{
			ID: id, Name: "Node id length", Status: "draft", Version: 1, Revision: 1,
			SandboxProfileID: "node-id-native",
			Nodes:            []domain.WorkflowNode{{ID: nodeID, Name: "实施", Type: "script", ScriptLanguage: "shell", Script: "true"}},
		}
	}

	long := strings.Repeat("n", domain.MaxWorkflowNodeIDLength+1)
	if err := s.PutWorkflow(workflow("wf-node-id-long", long)); err != nil {
		t.Fatalf("saving the draft must keep working: %v", err)
	}
	if _, err := s.PublishWorkflow("wf-node-id-long"); err == nil || !strings.Contains(err.Error(), "64") {
		t.Fatalf("publishing an overlong node id err = %v, want a 64-character limit", err)
	}

	boundary := strings.Repeat("n", domain.MaxWorkflowNodeIDLength)
	if err := s.PutWorkflow(workflow("wf-node-id-boundary", boundary)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PublishWorkflow("wf-node-id-boundary"); err != nil {
		t.Fatalf("a node id at the storage width must publish: %v", err)
	}
}
