---
name: af-ship
description: Deliver a D2R Offline Farming Bot feature from a brief, an existing PRD, or a technical design using the AF delivery workflow.
---

# AF feature delivery

Read [the delivery workflow](../../../docs/agents/delivery-workflow.md) and the root `AGENTS.md`. Use the user's input after `$af-ship` to select the starting point.

| Input | Start from |
| --- | --- |
| Feature description | Define the requirements and acceptance criteria |
| `--prd <path, URL, or GitHub issue>` | Review and use the supplied requirements |
| `--tech-design <path or URL>` | Review and use the supplied design |

If the selected mode has no source or the source is inaccessible, ask for it. Use the repo's issue tracker instructions for GitHub issues. Follow the defined review points and continue through the authorized phases. A request to install this skill does not start a delivery run.
