module Trends.Prompt exposing (prompt, storyPrompt)

{-| The first prompt of a session that discusses what Trends shows, put together
from docket's reply alone.
-}

import State.Snapshot.Trends exposing (Behind, Day, Discussed, DiscussedRole, Discussion, Epic, Line, Number, Standout, Trends, Verdict)
import Trends.Amount exposing (amount)
import Trends.Dates exposing (writtenDay)
import Trends.VerdictBox exposing (changeOf, comparedOf, epicParts, kindsLine, partOf, roseLine, tooFew, workLine)


{-| Nothing for a reply with nothing to discuss.
-}
prompt : Trends -> Maybe String
prompt trends =
    Maybe.map3 (written trends.project trends.behind) trends.day trends.verdict trends.discuss


written : String -> Maybe Behind -> Day -> Verdict -> Discussion -> String
written project behind day verdict discussion =
    let
        numbers : List (List String)
        numbers =
            if discussion.latest then
                []

            else
                [ List.map (lineOf verdict) verdict.lines
                , comparedOf verdict :: List.filterMap kindsLine verdict.lines ++ behindLines verdict behind
                ]

        listed : String
        listed =
            if discussion.latest then
                "The latest stories:"

            else
                "The "
                    ++ String.fromInt (List.length discussion.stories)
                    ++ " of the "
                    ++ String.fromInt discussion.of_
                    ++ " whose agents took most tokens:"
    in
    ([ "Docket's Trends says of " ++ project ++ ", as of " ++ asOf day ++ ": " ++ verdict.heading ++ "." ]
        :: numbers
        ++ [ [ listed ]
           , List.map storyOf discussion.stories
           , [ "First tell me what you think happened, and what in the stories, the commits or the transcripts shows it. Propose nothing and change nothing until we have talked about it." ]
           ]
    )
        |> List.map (String.join "\n")
        |> String.join "\n\n"


{-| The day the prompt is of, as far as it has come.
-}
asOf : Day -> String
asOf day =
    if day.relative == "today" then
        writtenDay day.date ++ " so far"

    else
        writtenDay day.date


{-| A metric's line as the box has it.
-}
lineOf : Verdict -> Line -> String
lineOf verdict line =
    "- "
        ++ line.name
        ++ ": "
        ++ (case line.compared of
                Just compared ->
                    let
                        change : String
                        change =
                            changeOf compared ++ partOf verdict line

                        mark : String
                        mark =
                            if compared.mark == "" then
                                ""

                            else
                                ", " ++ compared.mark
                    in
                    amount line.unit compared.typical
                        ++ ", was "
                        ++ amount line.unit compared.was
                        ++ (if change == "" then
                                ""

                            else
                                " (" ++ String.trim change ++ ")"
                           )
                        ++ mark

                Nothing ->
                    tooFew verdict line
           )


storyOf : Discussed -> String
storyOf story =
    let
        took : String
        took =
            amount "minutes" (toFloat story.workingMinutes)
                ++ (if story.agentsTokens > 0 then
                        ", " ++ amount "tokens" story.agentsTokens ++ ". " ++ byRole story.roles

                    else if story.mainTokens > 0 then
                        ", main session " ++ amount "tokens" story.mainTokens

                    else
                        ""
                   )
    in
    "- " ++ story.id ++ " (" ++ story.title ++ "): " ++ took


{-| What the agents of each role took of a story.
-}
byRole : List DiscussedRole -> String
byRole roles =
    let
        roleOf : DiscussedRole -> String
        roleOf role =
            role.role
                ++ " "
                ++ String.fromInt role.runs
                ++ (if role.runs == 1 then
                        " run, "

                    else
                        " runs, "
                   )
                ++ amount "tokens" role.tokens
    in
    "By role: " ++ String.join "; " (List.map roleOf roles)


{-| The prompt of one story that stands out, of the project shown; Nothing for
a reply without its day.
-}
storyPrompt : Trends -> Standout -> Maybe String
storyPrompt trends story =
    let
        numberOf : Number -> String
        numberOf n =
            "- " ++ n.name ++ ": " ++ amount n.unit n.value ++ ", usually " ++ amount n.unit n.usual

        onDay : Day -> String
        onDay day =
            ([ [ "Docket's Trends says that " ++ story.id ++ " (" ++ story.title ++ ") in " ++ trends.project ++ " stands out, as of " ++ asOf day ++ "." ]
             , List.map numberOf story.numbers
             ]
                ++ (if List.isEmpty story.roles then
                        []

                    else
                        [ [ byRole story.roles ] ]
                   )
                ++ [ [ "First tell me what you think happened, and what in the story, the commits or the transcripts shows it. Propose nothing and change nothing until we have talked about it." ] ]
            )
                |> List.map (String.join "\n")
                |> String.join "\n\n"
    in
    Maybe.map onDay trends.day


{-| The lines of what may be behind it, as the box has them.
-}
behindLines : Verdict -> Maybe Behind -> List String
behindLines verdict behind =
    case behind of
        Just found ->
            workLine verdict found
                :: List.filterMap identity
                    [ Maybe.map (epicLine verdict) found.epic
                    , roseLine found
                    ]

        Nothing ->
            []


epicLine : Verdict -> Epic -> String
epicLine verdict epic =
    let
        ( before, after ) =
            epicParts verdict epic
    in
    before ++ epic.id ++ after
