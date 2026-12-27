# Run — <project>

<!-- The tool, model and effort of the sessions that `spl` starts. Only a person writes and commits
     this file, and the loop stops a session that changes it. ralph.sh alone uses it only with
     --agent route, and without it nothing changes. -->

## Routing

<!-- Under this heading there are only rules, each on one line and only once. Leave out those that
     you do not need.
     A tool is a file in adapters/, without its ending. "-" leaves the model or the effort to the
     next rule with the same tool, and else to the tool.
     After ";" come the fallback candidates, in their order.
     Planning is the rule of stages 0 and 1, because they share a conversation. -->

- Planning: <tool>, <model>, <effort>
- Risk High: <tool>, <model>, <effort>; <tool>, <model>, <effort>
- Stage 2-test: <tool>, -, <effort>
- Stage 4-review: <tool>, <model>, <effort>
