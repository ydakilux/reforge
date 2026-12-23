package webui

// AdvisorEncoderResult holds the measured speed, output size, and VMAF score of
// one candidate encoder tested on the host PC.
type AdvisorEncoderResult struct {
	Encoder         string  `json:"encoder"`
	Label           string  `json:"label"`
	Kind            string  `json:"kind"` // "GPU" or "CPU"
	FPS             float64 `json:"fps"`
	SpeedX          float64 `json:"speedX"`
	OutputBytes     int64   `json:"outputBytes"`
	SizeVsRefPct    float64 `json:"sizeVsRefPct"`
	SizeVsHevcPct   float64 `json:"sizeVsHevcPct"`
	VMAF            float64 `json:"vmaf"`
	ParallelJobs    int     `json:"parallelJobs"`
	ParallelFPS     float64 `json:"parallelFps,omitempty"`
	ParallelGainPct float64 `json:"parallelGainPct,omitempty"`
	Error           string  `json:"error,omitempty"`
}

// AdvisorRecommendation represents a concrete 1-click config profile tailored
// to the host PC.
type AdvisorRecommendation struct {
	ID            string  `json:"id"` // "fast_gpu" or "archive_av1"
	Title         string  `json:"title"`
	Subtitle      string  `json:"subtitle"`
	Encoder       string  `json:"encoder"`
	QualityPreset string  `json:"qualityPreset"`
	TargetVMAF    float64 `json:"targetVmaf"`
	MinVMAF       float64 `json:"minVmaf"`
	FilmGrain     int     `json:"filmGrain"`
	ParallelJobs  int     `json:"parallelJobs"`
	Summary       string  `json:"summary"`
}

// AdvisorReport is the complete hardware & codec benchmark report returned by
// POST /api/advisor/run and shown in the TUI launcher.
type AdvisorReport struct {
	CPUCores        int                     `json:"cpuCores"`
	BestHEVC        string                  `json:"bestHevc"`
	BestAV1         string                  `json:"bestAv1"`
	HasVMAF         bool                    `json:"hasVmaf"`
	RefBytes        int64                   `json:"refBytes"`
	DurationMs      int64                   `json:"durationMs"`
	Results         []AdvisorEncoderResult  `json:"results"`
	Recommendations []AdvisorRecommendation `json:"recommendations"`
}
