# docket

Docket is my personal harness for driving work. It starts the sessions
that do it, brings me only what needs me, and shows me how it is going,
so that I can spend my time on where things are heading.

## Outcomes

- Day-to-day work goes on without me talking to Claude directly.
- I am asked only what needs me, in one place, and no answer is lost.
- Work goes on while I am away. Regular routines run on their own, so
  that I do not have to remember them: reviewing feedback, suggesting
  fixes, and so on.
- Improvements are built without my yes, inside limits I trust, and I
  see them afterwards in the daily report. Today I approve them all;
  that goes step by step, as the limits prove themselves.
- I see early when the cost of work or the shape of the code goes the
  wrong way, and can start a session about it from there.

## What matters, in order

1. **Security.** Docket has one user and full access to my machine. What
   counts is who can reach it, steer a session or read my data. Being
   slow is not a security problem, as long as it does not take all of
   the machine's CPU or memory.
2. **Never lose an answer or a log line.**
3. **Easy to change.**
4. **Sessions keep running without me.**
5. **Speed and cost.**

## What it holds

Each area owns its words; `script/context --area docket` lists the
areas. This is only the big picture:

| Part             | What it is for                                                                 |
| ---------------- | ------------------------------------------------------------------------------ |
| Sessions         | Starting them, following them, ending them                                     |
| Threads and asks | What sessions need from me, and what I answered                                |
| Feed             | What might change my mind: I see what changed and can act, without being asked |
| Backlog          | What to build next, and the scheduler that starts it                           |
| Routines         | Work that comes back on a schedule                                             |
| Log              | Everything that happened. The source of truth                                  |
| Daily report     | Cost, delivery time, tests, size and connections over time                     |

## What it does not hold

How software should be designed and built.

## Where it is going

- Docket coordinates the planning, and handles the lifecycle of
  delivering what has been planned: from a phase of a feature, through
  its stories, to landed work and the next phase.
- Long talks about direction can be held here too.

## Bets, and what would prove them wrong

- **I can hold the direction in my head, and little waits for me,**
  because asks come ready to answer and I can see what is planned. Wrong
  if work often stands still for my answer, or I have to ask a session
  what is going on.
- **Work costs fewer tokens when docket's code does the running of it,
  and we measure it.** Wrong if similar beads cost as much as before.
- **Docket has removed the need for majordomo.** Wrong if fewer runs
  land without help, or they ask me more.
- **A daily look at the shape catches drift.** Wrong if I am still
  surprised by a file or a package that grew.
