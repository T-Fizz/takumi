## takumi lint

Run lint phase for packages

### Synopsis

Run the lint phase for one or more packages.
If no packages are specified, runs for all packages that define it.

```
takumi lint [packages...] [-- arguments...] [flags]
```

### Options

```
      --affected   Only run for packages affected by changes
      --dry-run    Show execution plan without running anything
  -h, --help       help for lint
      --no-cache   Skip cache and force execution
      --verbose    Stream complete command output
```

### SEE ALSO

* [takumi](takumi.md)	 - Takumi (匠) — AI-aware, language-agnostic package builder
