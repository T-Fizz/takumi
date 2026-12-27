## takumi release

Run the release phase defined in this workspace

### Synopsis

This command comes from a release phase in takumi-pkg.yaml.
Without package names, it runs in every package that defines the phase.

```
takumi release [packages...] [-- arguments...] [flags]
```

### Options

```
      --affected   Run only changed packages and their dependents
      --dry-run    Show the plan without running commands
  -h, --help       help for release
      --no-cache   Run without reading or writing the cache
      --verbose    Stream complete command output
```

### SEE ALSO

* [takumi](takumi.md)	 - Run project commands in dependency order
