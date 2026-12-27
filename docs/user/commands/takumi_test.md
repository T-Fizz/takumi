## takumi test

Test packages in dependency order

### Synopsis

Run tests for packages in dependency order. If no packages are specified,
tests all packages in the workspace. Use --affected to test only changed
packages and their downstream dependents.

```
takumi test [packages...] [-- arguments...] [flags]
```

### Options

```
      --affected   Run only changed packages and their dependents
      --dry-run    Show the plan without running commands
  -h, --help       help for test
      --no-cache   Run without reading or writing the cache
      --verbose    Stream complete command output
```

### SEE ALSO

* [takumi](takumi.md)	 - Run project commands in dependency order
