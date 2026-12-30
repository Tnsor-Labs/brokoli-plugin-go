# Go parts for Brokoli plugins

What a [Brokoli](https://github.com/Tnsor-Labs/brokoli) plugin in Go needs when its steps start something
elsewhere, wait for it and stop it: a job on a cluster, a query in a warehouse. It uses the standard
library only.

| Package | |
|---|---|
| `action` | The plugin protocol for node types of kind `action`. You write `Look`, which says whether the step is done, and `Stop`. The package calls them, decides when a step stays and when it asks the server to call again later, and cleans up after an error. |
| `config` | Reads the config of a node. It refuses a setting that does not exist, and takes a number or flag that came from a parameter as a text. |
| `rest` | A client for JSON APIs. It tells an answer that says no from no answer at all, which decides whether a step fails or waits. |
| `script` | Divides a SQL script into its statements, by the rules of Hive or Spark. |
| `actiontest` | Plays the server for the tests of a step: each look comes from a new process, with the state that the last one left. |

[brokoli-plugin-spark](https://github.com/Tnsor-Labs/brokoli-plugin-spark) is built on it. The protocol is
described in Brokoli's [community plugins](https://github.com/Tnsor-Labs/brokoli/blob/main/docs/community-plugins.md).

## License

[Apache-2.0](LICENSE)
