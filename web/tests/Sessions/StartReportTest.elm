module Sessions.StartReportTest exposing (suite)

{-| What a filed report keeps of why a start was refused.
-}

import Expect exposing (Expectation)
import Main
import Page.Page as Page
import Sessions.StartFixtures exposing (filled, flagsHolding, selected)
import Sessions.StartForm as StartForm
import Set
import Test exposing (Test, describe, test)
import TestPage exposing (apply)


suite : Test
suite =
    describe "a filed report keeps only the first line of a reason of several lines"
        (List.map
            (\( name, model, summary ) ->
                test name <|
                    \_ ->
                        model
                            |> Expect.all
                                [ reported summary .page
                                , reported summary .refPage
                                ]
            )
            [ ( "of the start the form takes back", apply [ submit, refused ] filled, envrcSummary )
            , ( "of a start held behind another", apply [ refused ] twoWaiting, envrcSummary )
            , ( "of a start on beads", apply [ submit, refused ] selected, envrcSummary )
            , ( "in whatever words docket gives it"
              , apply [ submit, TestPage.replyRefused "page-1:s1" "direnv failed in /work/docket:\nTOKEN=hunter2" ] filled
              , "direnv failed in /work/docket"
              )
            , ( "with no colon to end its first line"
              , apply [ submit, TestPage.replyRefused "page-1:s1" "direnv failed in /work/docket\nTOKEN=hunter2" ] filled
              , "direnv failed in /work/docket"
              )
            ]
        )


envrcSummary : String
envrcSummary =
    "the .envrc in /work/docket did not load"


submit : Page.Msg
submit =
    Page.StartFormMsg StartForm.StartSubmitted


refused : Page.Msg
refused =
    TestPage.replyRefused "page-1:s1" "the .envrc in /work/docket did not load:\nTOKEN=hunter2\nexit status 1"


{-| A page reloaded with two starts waiting.
-}
twoWaiting : Page.Model
twoWaiting =
    Main.init
        (flagsHolding "page-2"
            (List.foldl TestPage.storageWrite
                []
                (Main.unsentWritesFor filled submit
                    ++ Main.unsentWritesFor (apply [ Page.StartFormMsg (StartForm.StartPromptTyped "second") ] { filled | page = "page-3" }) submit
                )
            )
        )
        |> Tuple.first


{-| That the page as the report holds it in this form gives the summary, and
nothing else, as every reason for a refusal.
-}
reported : String -> ({ page : String, refPage : String } -> String) -> Page.Model -> Expectation
reported summary formOf model =
    let
        text : String
        text =
            formOf (Page.reportedPage model { x = 0, y = 0 } model.reporter)

        reasons : List String
        reasons =
            String.split "\"refused\":\"" text
                |> List.drop 1
                |> List.filterMap (String.split "\"" >> List.head)
    in
    Expect.all
        [ \_ -> Set.fromList reasons |> Expect.equal (Set.singleton summary)
        , \_ -> String.contains "hunter2" text |> Expect.equal False
        ]
        ()
