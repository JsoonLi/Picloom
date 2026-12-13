package generation

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image2ai/internal/domain"
	"net/http"
	"testing"
)

func TestOfficialQualityInJSONAndMultipartRequests(t *testing.T) {
	for _, tc := range []struct {
		name, url, quality, want string
	}{
		{"legacy official", "https://api.openai.com/v1", "", "low"},
		{"official low", "https://api.openai.com/v1/", "low", "low"},
		{"official medium", "https://api.openai.com/v1", "medium", "medium"},
		{"official high", "https://api.openai.com/v1", "high", "high"},
		{"official auto", "https://api.openai.com/v1", "auto", "auto"},
		{"compatible provider", "https://example.com/v1", "", ""},
		{"changed away from official", "https://example.com/v1", "high", ""},
		{"lookalike hostname", "https://api.openai.com.example.com/v1", "", ""},
	} {
		for _, references := range []bool{false, true} {
			name := tc.name + "/json"
			if references {
				name = tc.name + "/multipart"
			}
			t.Run(name, func(t *testing.T) {
				store := &memoryStore{config: domain.Config{Providers: []domain.Provider{{
					ID: "provider", Name: "官方", BaseURL: tc.url, Quality: tc.quality, Models: []string{"gpt-image-2"},
				}}}}
				args := domain.GenerateArgs{ProviderID: "provider", Model: "gpt-image-2", Prompt: "an anatomical heart diagram", Size: "2048x2048"}
				if references {
					args.ReferenceImages = []string{DataURL(fixturePNG(), "image/png")}
				}
				p, err := New(store).prepare(args)
				if err != nil {
					t.Fatal(err)
				}
				fields := map[string]string{}
				if references {
					r, err := http.NewRequest("POST", "http://example.test", bytes.NewReader(p.body))
					if err != nil {
						t.Fatal(err)
					}
					r.Header.Set("Content-Type", p.contentType)
					if err := r.ParseMultipartForm(1 << 20); err != nil {
						t.Fatal(err)
					}
					defer r.MultipartForm.RemoveAll()
					for key, values := range r.MultipartForm.Value {
						fields[key] = values[0]
					}
				} else {
					var body map[string]any
					if err := json.Unmarshal(p.body, &body); err != nil {
						t.Fatal(err)
					}
					for key, value := range body {
						if text, ok := value.(string); ok {
							fields[key] = text
						}
					}
				}
				if fields["quality"] != tc.want {
					t.Fatalf("quality = %q, want %q", fields["quality"], tc.want)
				}
				if tc.want == "" {
					if _, sent := fields["quality"]; sent || fields["response_format"] != "b64_json" {
						t.Fatal("changed the compatible provider request contract")
					}
				} else if _, sent := fields["response_format"]; sent {
					t.Fatal("official GPT Image requests must omit the unsupported response_format")
				}
				for _, field := range p.plan.Fields {
					if field.Name == "quality" && field.Value != tc.want {
						t.Fatal("request preview differs from the outgoing quality")
					}
				}
			})
		}
	}
}

func TestNormalizeRejectsInvalidQuality(t *testing.T) {
	_, err := NormalizeProviders([]domain.Provider{{ID: "official", BaseURL: "https://api.openai.com/v1", Models: []string{"gpt-image-2"}, Quality: "ultra"}})
	if err == nil {
		t.Fatal("unsupported quality accepted")
	}
}

func TestOfficialSizeIsShrunkBeforeRequest(t *testing.T) {
	for _, references := range []bool{false, true} {
		t.Run(fmt.Sprintf("references=%v", references), func(t *testing.T) {
			store := &memoryStore{config: domain.Config{Providers: []domain.Provider{{
				ID: "official", Name: "Official", BaseURL: "https://api.openai.com/v1",
				Models: []string{"gpt-image-2"},
			}}}}
			args := domain.GenerateArgs{ProviderID: "official", Model: "gpt-image-2", Prompt: "a portrait", Size: "3552x4736"}
			if references {
				args.ReferenceImages = []string{DataURL(fixturePNG(), "image/png")}
			}
			p, err := New(store).prepare(args)
			if err != nil {
				t.Fatal(err)
			}
			if p.args.Size != "2480x3312" {
				t.Fatalf("prepared size = %q", p.args.Size)
			}
			var sent string
			for _, field := range p.plan.Fields {
				if field.Name == "size" {
					sent = field.Value
				}
			}
			if sent != "2480x3312" {
				t.Fatalf("planned size = %q", sent)
			}
		})
	}
}

func TestCompatibleProviderSizeIsNotShrunk(t *testing.T) {
	store := &memoryStore{config: domain.Config{Providers: []domain.Provider{{
		ID: "compatible", Name: "Compatible", BaseURL: "https://example.com/v1",
		Models: []string{"gpt-image-2"},
	}}}}
	p, err := New(store).prepare(domain.GenerateArgs{ProviderID: "compatible", Model: "gpt-image-2", Prompt: "a portrait", Size: "3552x4736"})
	if err != nil {
		t.Fatal(err)
	}
	if p.args.Size != "3552x4736" {
		t.Fatalf("compatible provider size changed to %q", p.args.Size)
	}
}
