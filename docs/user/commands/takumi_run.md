## takumi run

Run any named phase (alias — you can also use 'takumi <phase>' directly)

### Synopsis

Run an arbitrary phase (e.g., lint, deploy) for one or more packages.
If no packages are specified, runs the phase for all packages that define it.

Note: phases defined in your workspace are also available as top-level commands.
For example, 'takumi deploy' is equivalent to 'takumi run deploy'.

```
takumi run <phase> [packages...] [-- arguments...] [flags]
```

### Options

```
      --affected   Only run for packages affected by changes
      --dry-run    Show execution plan without running anything
  -h, --help       help for run
      --no-cache   Skip cache and force execution
      --verbose    Stream complete command output
```

### SEE ALSO

* [takumi](takumi.md)	 - Takumi (匠) — AI-aware, language-agnostic package builder
