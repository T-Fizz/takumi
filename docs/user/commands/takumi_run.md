## takumi run

Run a named phase

### Synopsis

Run a phase in the selected packages or in every package that defines it.
For example, takumi run lint runs the lint phase. You can also use takumi lint
unless a built-in command already uses that name.

```
takumi run <phase> [packages...] [-- arguments...] [flags]
```

### Options

```
      --affected   Run only changed packages and their dependents
      --dry-run    Show the plan without running commands
  -h, --help       help for run
      --no-cache   Run without reading or writing the cache
      --verbose    Stream complete command output
```

### SEE ALSO

* [takumi](takumi.md)	 - Run project commands in dependency order
