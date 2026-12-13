module github.com/yakbd/yakbd-cli

go 1.26

// Versions before 0.12.0 read the withdrawn formats 0.1 to 0.8; 0.12.0 and later read format 0.12.
retract [v0.0.0, v0.11.0]
