## takumi completion fish

Generate the autocompletion script for fish

### Synopsis

Generate the autocompletion script for the fish shell.

To load completions in your current shell session:

	takumi completion fish | source

To load completions for every new session, execute once:

	takumi completion fish > ~/.config/fish/completions/takumi.fish

You will need to start a new shell for this setup to take effect.


```
takumi completion fish [flags]
```

### Options

```
  -h, --help              help for fish
      --no-descriptions   disable completion descriptions
```

### SEE ALSO

* [takumi completion](takumi_completion.md)	 - Generate the autocompletion script for the specified shell
