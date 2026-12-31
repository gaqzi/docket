module Trends.Prompt exposing (prompt)

{-| The first prompt of a session that discusses what Trends shows, put together
from docket's reply alone.
-}

import State.Snapshot.Trends exposing (Day, Discussed, DiscussedRole, Discussion, Line, Trends, Verdict)
import Trends.Amount exposing (amount)
import Trends.Dates exposing (writtenDay)
import Trends.VerdictBox exposing (changeOf, comparedOf, kindsLine, partOf, tooFew)


{-| Nothing for a reply with nothing to discuss.
-}
prompt : Trends -> Maybe String
prompt trends =
    Maybe.map3 (written trends.project) trends.day trends.verdict trends.discuss


written : String -> Day -> Verdict -> Discussion -> String
written project day verdict discussion =
    let
        asOf : String
        asOf =
            if day.relative == "today" then
                writtenDay day.date ++ " so far"

            else
                writtenDay day.date

        numbers : List (List String)
        numbers =
            if discussion.latest then
                []

            else
                [ List.map (lineOf verdict) verdict.lines
                , comparedOf verdict :: List.filterMap kindsLine verdict.lines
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
    ([ "Docket's Trends says of " ++ project ++ ", as of " ++ asOf ++ ": " ++ verdict.heading ++ "." ]
        :: numbers
        ++ [ [ listed ]
           , List.map storyOf discussion.stories
           , [ "First tell me what you think happened, and what in the stories, the commits or the transcripts shows it. Propose nothing and change nothing until we have talked about it." ]
           ]
    )
        |> List.map (String.join "\n")
        |> String.join "\n\n"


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

        took : String
        took =
            amount "minutes" (toFloat story.workingMinutes)
                ++ (if story.agentsTokens > 0 then
                        ", " ++ amount "tokens" story.agentsTokens ++ ". By role: " ++ String.join "; " (List.map roleOf story.roles)

                    else if story.mainTokens > 0 then
                        ", main session " ++ amount "tokens" story.mainTokens

                    else
                        ""
                   )
    in
    "- " ++ story.id ++ " (" ++ story.title ++ "): " ++ took
