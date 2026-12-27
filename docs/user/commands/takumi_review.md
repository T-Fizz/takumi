## takumi review

Review workspace changes with Anthropic or OpenAI

### Synopsis

Send changes since the base ref to a model for review. The reviewer can
read files and run commands. The default base is HEAD.

Set ANTHROPIC_API_KEY or OPENAI_API_KEY. Use --provider and --model
to choose which service and model to use.

```
takumi review [flags]
```

### Options

```
      --base string       base ref for diff (e.g. main, HEAD~3) (default "HEAD")
  -h, --help              help for review
      --max-turns int     maximum agent turns (default 20)
      --model string      LLM model (default: auto-detected from provider)
  -o, --output string     write review to file (default: .takumi/reviews/<timestamp>.md)
      --provider string   LLM provider: anthropic, openai (default: auto-detected from env)
```

### SEE ALSO

* [takumi](takumi.md)	 - Run project commands in dependency order
