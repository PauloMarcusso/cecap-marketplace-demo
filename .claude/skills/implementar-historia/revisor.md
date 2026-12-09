# Briefing: review a subtask or the whole story

<!-- Variable part of the request to the `revisor` agent (.claude/agents/revisor.md, which holds
how to review, the checklist and the report format). Replace each {...} and pass the text, without
this comment, as the `prompt`. In the final review, the scope is the whole story: all the criteria
and the origin/main...HEAD range. In a subtask review, {CRITERIA} = the subtask's own and, of the
story's, only the ones it delivers. -->

Review the scope and range below, on branch `{BRANCH}`.

## What was asked

{SUBTASK_OR_STORY_TEXT}

## From the story, what applies

**Acceptance criteria:**
{CRITERIA}

**Out of scope:**
{OUT_OF_SCOPE}

**Decisions made:**
{DECISIONS}

## Scope and range

Scope: {SCOPE} (subtask #N or the whole story #N)
Range to review: `{RANGE}` (`<base>..HEAD` for a subtask; `origin/main...HEAD` in the final review)
