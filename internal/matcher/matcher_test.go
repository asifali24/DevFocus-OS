package matcher

import (
	"testing"

	"devfocus-os/internal/topics"
)

func TestEvaluateVideo(t *testing.T) {
	settings := topics.DefaultFilterSettings()
	settings.CustomTopics = []topics.CustomTopic{
		{ID: "minecraft-modding", Label: "Minecraft Modding", Enabled: true},
	}
	settings.TrustedChannels = []topics.TrustedChannel{
		{ID: "fireship", Name: "Fireship", Enabled: true},
	}
	c := Compile(settings)

	cases := []struct {
		name      string
		video     VideoInfo
		wantAllow bool
		wantWhy   string
	}{
		{
			name:      "Spring Boot hyphenated",
			video:     VideoInfo{Title: "Spring-Boot Microservices with Kafka", Channel: "Java Brains"},
			wantAllow: true,
			wantWhy:   "builtin_topic",
		},
		{
			name:      "C++20 symbol boundary",
			video:     VideoInfo{Title: "Modern C++20 Coroutines Explained", Channel: "CppCon"},
			wantAllow: true,
			wantWhy:   "builtin_topic",
		},
		{
			name:      "C# and .NET symbol boundary",
			video:     VideoInfo{Title: "Building APIs in C#12 and .NET 9", Channel: "DotNet"},
			wantAllow: true,
			wantWhy:   "builtin_topic",
		},
		{
			name:      "HTTP/3 networking",
			video:     VideoInfo{Title: "How HTTP/3 and QUIC beat TCP head-of-line blocking", Channel: "Hussein Nasser"},
			wantAllow: true,
			wantWhy:   "builtin_topic",
		},
		{
			name:      "Noise collision Minecraft Java Edition blocked",
			video:     VideoInfo{Title: "Minecraft Java Edition Survival Episode 10", Channel: "Gamer123"},
			wantAllow: false,
			wantWhy:   "noise_excluded",
		},
		{
			name:      "Noise collision Taylor Swift blocked",
			video:     VideoInfo{Title: "Taylor Swift Live Eras Tour Full Concert", Channel: "PopMusic"},
			wantAllow: false,
			wantWhy:   "noise_excluded",
		},
		{
			name:      "Non-programming react video blocked",
			video:     VideoInfo{Title: "My Parents React to Viral TikTok Dances!", Channel: "VlogFam"},
			wantAllow: false,
			wantWhy:   "not_programming",
		},
		{
			name:      "YouTube Short blocked even with Java title",
			video:     VideoInfo{Title: "Java 21 tip in 30 seconds", Channel: "CodeShorts", IsShort: true},
			wantAllow: false,
			wantWhy:   "shorts_hidden",
		},
		{
			name:      "Trusted channel allowed regardless of title",
			video:     VideoInfo{Title: "Everything is broken today", Channel: "@Fireship"},
			wantAllow: true,
			wantWhy:   "trusted_channel",
		},
		{
			name:      "Custom topic overrides noise exclusion",
			video:     VideoInfo{Title: "Minecraft Modding Tutorial in Java", Channel: "ModDev"},
			wantAllow: true,
			wantWhy:   "custom_topic",
		},
		{
			name: "News video with https URL in description is NOT Computer Networking",
			video: VideoInfo{
				Title:       "Breaking News Update Today",
				Channel:     "The Lallantop",
				Description: "Follow us on https://instagram.com/thelallantop and www.example.com",
			},
			wantAllow: false,
			wantWhy:   "not_programming",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dec := c.Evaluate(tc.video)
			if dec.Allow != tc.wantAllow {
				t.Fatalf("Evaluate(%q) allow=%v (reason=%s), want allow=%v", tc.video.Title, dec.Allow, dec.Reason, tc.wantAllow)
			}
			if tc.wantWhy != "" && dec.Reason != tc.wantWhy {
				t.Fatalf("Evaluate(%q) reason=%q, want %q", tc.video.Title, dec.Reason, tc.wantWhy)
			}
		})
	}
}
