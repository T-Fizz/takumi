## takumi build

Build packages in dependency order

### Synopsis

Build packages in dependency order. If no packages are specified, builds all
packages in the workspace. Use --affected to build only changed packages
and their downstream dependents.

Subcommands:
  clean    Remove build artifacts

```
takumi build [packages...] [-- arguments...] [flags]
```

### Options

```
      --affected   Run only changed packages and their dependents
      --dry-run    Show the plan without running commands
  -h, --help       help for build
      --no-cache   Run without reading or writing the cache
      --verbose    Stream complete command output
```

### SEE ALSO

* [takumi](takumi.md)	 - Run project commands in dependency order
* [takumi build clean](takumi_build_clean.md)	 - Remove build artifacts
