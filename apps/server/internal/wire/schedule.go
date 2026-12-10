package wire

// ScheduledJobList is every job the server runs on its own (ADR-0165), for Upkeep > Schedule.
type ScheduledJobList struct {
	Items []ScheduledJob `json:"items"`
}

// ScheduledJob is one job the server runs on its own: when it last ran, whether it worked and when it runs next.
type ScheduledJob struct {
	Key         string `json:"key" doc:"Stable name of the job, used to start it with Run now."`
	Name        string `json:"name"`
	Description string `json:"description"`
	Group       string `json:"group" enum:"library,online,mail,housekeeping"`
	// EverySeconds is absent when each library or feed has its own interval (see targets).
	EverySeconds *int64 `json:"everySeconds,omitempty" doc:"How often the job runs. Absent when each library or feed has its own interval."`
	Running      bool   `json:"running"`
	// LastRun is absent until the job has run once.
	LastRun             *ScheduledJobRun     `json:"lastRun,omitempty"`
	LastSuccessAt       *string              `json:"lastSuccessAt,omitempty" format:"date-time"`
	FailingSince        *string              `json:"failingSince,omitempty" format:"date-time" doc:"When the job's current run of failures began."`
	ConsecutiveFailures int                  `json:"consecutiveFailures" doc:"Failed runs in a row; 0 when the last run worked."`
	NextRunAt           *string              `json:"nextRunAt,omitempty" format:"date-time" doc:"About when the job runs next; absent when not known."`
	CanRunNow           bool                 `json:"canRunNow" doc:"Whether an administrator can start the job out of turn."`
	History             []ScheduledJobRun    `json:"history" doc:"The newest runs, newest first."`
	TargetKind          *string              `json:"targetKind,omitempty" enum:"library,feed" doc:"What each entry of targets is."`
	Targets             []ScheduledJobTarget `json:"targets,omitempty" doc:"Each library or feed the job runs for, with its own schedule."`
}

// ScheduledJobRun is one run of a scheduled job.
type ScheduledJobRun struct {
	StartedAt  string  `json:"startedAt" format:"date-time"`
	DurationMs int64   `json:"durationMs"`
	OK         bool    `json:"ok"`
	Error      *string `json:"error,omitempty"`
}

// ScheduledJobTarget is one library or podcast feed a job runs for.
type ScheduledJobTarget struct {
	ID           string  `json:"id" format:"uuid"`
	Name         string  `json:"name"`
	EverySeconds int64   `json:"everySeconds"`
	Running      bool    `json:"running"`
	LastRunAt    *string `json:"lastRunAt,omitempty" format:"date-time"`
	OK           *bool   `json:"ok,omitempty" doc:"Whether the last run worked; absent before the first."`
	Error        *string `json:"error,omitempty"`
	NextRunAt    *string `json:"nextRunAt,omitempty" format:"date-time"`
}
