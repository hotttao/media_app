package catalogmcp

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

const (
	imageDefinition = "219a8fe6-3136-481a-9d25-cd8dfce29d23"
	imageRef        = "05517a3b-35f6-44ae-b443-b84c50e33fe2"
	selectedImage   = "f1524536-8404-42f6-b943-a537f4d7d10d"
	imageRequest    = "d82fd5e8-a0ea-4e40-8f5d-a7cb7a693281"
	imageJob        = "83196847-0863-4927-9650-f9559d493a06"
	reviewPath      = imagesPath + "/review"
	imageJobs       = imagesPath + "/jobs"
	testPixel       = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aXioAAAAASUVORK5CYII="
)

func TestDesktopImagesRequireProductReview(t *testing.T) {
	for _, tc := range []struct {
		mode, capability, binding, evidence string
	}{
		{"manual", "chatgpt.image", "pull:chatgpt", "user_selection"},
		{"auto", "chatgpt.image.auto", "pull:chatgpt-auto", "worker_generated"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			testImageOrder(t, tc.mode, tc.capability, tc.binding, tc.evidence)
		})
	}
}

func testImageOrder(t *testing.T, mode, capability, queue, evidence string) {
	auto := mode == "auto"
	var writes atomic.Int32
	var disabled, invalidEvidence, revoked, otherTask atomic.Bool
	pixels, _ := base64.StdEncoding.DecodeString(testPixel)
	type obj = map[string]any
	refs := []string{imageRef, workflowID, imageRef}
	h := panelServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.RequestURI() != "/_saas/media-workflow/catalog" || r.Header.Get("Authorization") != "Bearer managed-bearer-u1" {
			t.Error("invalid destination or subject")
		}
		var row struct {
			Name  string `json:"name"`
			Input obj    `json:"input"`
			Key   string `json:"request_key"`
		}
		if json.NewDecoder(r.Body).Decode(&row) != nil {
			t.Error("bad request")
			return
		}
		image := func(id string) obj {
			out := obj{"resource_id": id, "name": "blue", "mime_type": "image/png", "size": len(pixels), "width": 1, "height": 1, "definition_id": imageDefinition, "sha256": fmt.Sprintf("%x", sha256.Sum256(pixels)), "content_base64": testPixel}
			if id == selectedImage {
				out["job_id"] = imageJob
				if !invalidEvidence.Load() {
					out["evidence_kind"] = evidence
				} else if auto {
					out["evidence_kind"] = "user_selection"
				}
			}
			return out
		}
		job := func(status string) obj {
			binding := queue
			if otherTask.Load() {
				binding = "pull:other"
			}
			return obj{"job_id": imageJob, "direct": true, "name": capability, "status": status, "steps": []obj{{"capability": capability, "binding": binding}}, "inputs": obj{"image_01": imageRef, "image_02": workflowID, "image_03": imageRef}, "outputs": obj{"image": selectedImage}, "secret": "not_returned"}
		}
		var result any
		switch row.Name {
		case "list_workflow_capabilities":
			if row.Input["query"] != capability {
				t.Error("wrong capability query")
			}
			result = obj{"items": []obj{{"key": capability, "binding": queue, "output": "image", "ports": []string{"images"}, "interactive_image": !auto && !disabled.Load(), "automatic_image": auto && !disabled.Load(), "definition_id": imageDefinition, "image_inputs": obj{"min_images": 0, "max_images": 4, "max_prompt_chars": 7500, "prompt_required": true}}}}
		case "list_resources":
			if row.Input["definition_id"] != imageDefinition {
				t.Error("missing definition filter")
			}
			result = obj{"items": []obj{image(imageRef)}}
		case "get_resource":
			if revoked.Load() {
				fmt.Fprint(w, `{"code":"forbidden"}`)
				return
			}
			result = image(row.Input["resource_id"].(string))
		case "invoke_workflow_capability":
			writes.Add(1)
			inputs := row.Input["inputs"].(obj)
			got := inputs["images"].([]any)
			if row.Key != "desktop-image:"+imageRequest || len(row.Input) != 2 || row.Input["capability"] != capability || len(inputs) != 2 || inputs["prompt"] != "蓝杯" || len(got) != len(refs) {
				t.Error("invalid invocation")
			}
			for k, id := range got {
				if refs[k] != id {
					t.Error("wrong input order")
				}
			}
			result = job("waiting")
		case "get_job":
			if row.Input["job_id"] != imageJob {
				t.Error("wrong id")
			}
			result = job("succeeded")
		case "list_jobs":
			result = obj{"items": []obj{job("succeeded")}}
		default:
			t.Errorf("unexpected tool %v", row.Name)
		}
		json.NewEncoder(w).Encode(obj{"data": result})
	})
	session := panelCookie(t, h, editorToken)
	read := panelCookie(t, h, viewerToken)
	restricted := panelCookie(t, h, restrictedToken)
	draft := fmt.Sprintf(`{"prompt":" 蓝杯 ","images":[%q,%q,%q],"request_key":%q}`, refs[0], refs[1], refs[2], imageRequest)
	path := imagesPath
	if auto {
		path += "?mode=auto&after=" + imageRequest
		draft = draft[:len(draft)-1] + `,"mode":"auto"}`
	}
	requestWeb(t, h, 401, "POST", reviewPath, draft, editor, jsonType, origin)
	requestWeb(t, h, 403, "POST", reviewPath, draft, session, jsonType)
	requestWeb(t, h, 403, "POST", reviewPath, draft, read, jsonType, origin)
	requestWeb(t, h, 403, "POST", reviewPath, draft, restricted, jsonType, origin)
	for _, query := range []string{"?owner=u2", "?mode=invalid", "?mode=auto&mode=manual", "?mode=", "?after=" + imageRequest + "&after=" + imageRequest} {
		requestWeb(t, h, 400, "GET", imagesPath+query, "", session)
	}
	requestWeb(t, h, 400, "GET", imageJobs+"?mode=auto", "", session)
	for _, value := range []string{`null`, `"other"`, `""`, `"manual","mode":"auto"`} {
		requestWeb(t, h, 400, "POST", reviewPath, draft[:len(draft)-1]+`,"mode":`+value+"}", session, jsonType, origin)
	}
	for _, bad := range []string{strings.Replace(draft, "蓝杯", " ", 1), strings.Replace(draft, "蓝杯", strings.Repeat("字", 7501), 1), draft[:len(draft)-1] + `,"capability":"other"}`, draft[:len(draft)-1] + `,"images":[]}`, strings.Replace(draft, "]", fmt.Sprintf(",%q,%q]", imageRef, imageRef), 1)} {
		requestWeb(t, h, 400, "POST", reviewPath, bad, session, jsonType, origin)
	}
	opts := requestWeb(t, h, 200, "GET", path, "", session)
	if !strings.Contains(opts.Body.String(), queue) || !strings.Contains(opts.Body.String(), `"mode":"`+mode+`"`) || strings.Contains(opts.Body.String(), testPixel) || !strings.Contains(opts.Body.String(), imageRef) {
		t.Fatal("unexpected list response")
	}
	var review struct {
		Confirmation  string
		Mode, Binding string
		References    []struct {
			ID string `json:"resource_id"`
		}
	}
	rr := requestWeb(t, h, 200, "POST", reviewPath, draft, session, jsonType, origin)
	if json.Unmarshal(rr.Body.Bytes(), &review) != nil || review.Confirmation == "" || review.Mode != mode || review.Binding != queue || len(review.References) != 3 || writes.Load() != 0 {
		t.Fatal("not a read-only review")
	}
	for idx, ref := range review.References {
		if ref.ID != refs[idx] {
			t.Fatal("wrong review order")
		}
	}
	confirm := fmt.Sprintf(`{"confirmation":%q,"confirmed":true}`, review.Confirmation)
	other := confirm[:len(confirm)-1] + `,"mode":"auto"}`
	if auto {
		confirm, other = other, confirm
	}
	requestWeb(t, h, 409, "POST", imageJobs, other, session, jsonType, origin)
	requestWeb(t, h, 403, "POST", imageJobs, confirm, read, jsonType, origin)
	requestWeb(t, h, 400, "POST", imageJobs, strings.Replace(confirm, "true", "false", 1), session, jsonType, origin)
	requestWeb(t, h, 400, "POST", imageJobs, confirm[:len(confirm)-1]+`,"prompt":"change"}`, session, jsonType, origin)
	requestWeb(t, h, 409, "POST", imageJobs, confirm, panelCookie(t, h, editorToken), jsonType, origin)
	disabled.Store(true)
	requestWeb(t, h, 404, "POST", imageJobs, confirm, session, jsonType, origin)
	disabled.Store(false)
	revoked.Store(true)
	requestWeb(t, h, 403, "POST", imageJobs, confirm, session, jsonType, origin)
	revoked.Store(false)
	if writes.Load() != 0 {
		t.Fatal("unauthorized submission")
	}
	for range 2 {
		out := requestWeb(t, h, 200, "POST", imageJobs, confirm, session, jsonType, origin)
		if strings.Contains(out.Body.String(), "not_returned") || !strings.Contains(out.Body.String(), imageJob) {
			t.Fatal("bad job projection")
		}
	}
	if writes.Load() != 2 {
		t.Fatal("expected idempotent request replay")
	}
	history := requestWeb(t, h, 200, "GET", imageJobs, "", session)
	if !strings.Contains(history.Body.String(), `"mode":"`+mode+`"`) || !strings.Contains(history.Body.String(), imageJob) {
		t.Fatal("no history")
	}
	item := imageJobs + "/" + imageJob
	otherTask.Store(true)
	requestWeb(t, h, 404, "POST", item+"/cancel", `{"confirmed":true}`, session, jsonType, origin)
	otherTask.Store(false)
	invalidEvidence.Store(true)
	requestWeb(t, h, 409, "GET", item, "", session)
	invalidEvidence.Store(false)
	res := requestWeb(t, h, 200, "GET", item, "", session)
	var finished struct{ Images []string }
	if json.Unmarshal(res.Body.Bytes(), &finished) != nil || !slices.Equal(finished.Images, refs) || !strings.Contains(res.Body.String(), testPixel) || !strings.Contains(res.Body.String(), evidence) {
		t.Fatal("missing selected result")
	}
	empty := fmt.Sprintf(`{"request_key":%q,"prompt":"蓝杯","images":[]}`, imageRequest)
	if auto {
		empty = empty[:len(empty)-1] + `,"mode":"auto"}`
	}
	requestWeb(t, h, 200, "POST", reviewPath, empty, session, jsonType, origin)
	requestWeb(t, h, 409, "POST", imageJobs, confirm, session, jsonType, origin)
}
