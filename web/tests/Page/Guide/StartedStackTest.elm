module Page.Guide.StartedStackTest exposing (captions, suite)

import Expect
import Html.Attributes
import Page.Guide.Samples exposing (byCaption, linesRead, shown)
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, exactText, tag)
import TestQuery exposing (dataPart, dataPiece, openAttribute)


{-| The section's samples, in the order the guide draws them.
-}
captions : List String
captions =
    [ "started, short prompt"
    , "started, folded prompt"
    , "started, open prompt"
    , "started by the scheduler"
    , "started, landing"
    , "ended"
    , "replaced"
    , "replaced, nowhere to go"
    , "remove asked"
    ]


suite : Test
suite =
    describe "Guide.view"
        [ describe "the style guide shows a started stack with a first prompt"
            (List.map
                (\( caption, folds, openFolds ) ->
                    test caption <|
                        \_ ->
                            shown
                                |> Query.find [ tag "figure", attribute (Html.Attributes.attribute "data-sample" caption) ]
                                |> Query.find [ dataPiece "stack" ]
                                |> Query.find [ dataPart "started" ]
                                |> Expect.all
                                    [ Query.find [ dataPart "started-label" ] >> Query.has [ exactText "started by docket" ]
                                    , Query.find [ dataPart "first-prompt" ]
                                        >> Expect.all
                                            [ Query.findAll [ tag "details" ] >> Query.count (Expect.equal folds)
                                            , Query.findAll [ tag "details", openAttribute ] >> Query.count (Expect.equal openFolds)
                                            ]
                                    ]
                )
                [ ( "started, short prompt", 0, 0 )
                , ( "started, folded prompt", 1, 0 )
                , ( "started, open prompt", 1, 1 )
                ]
            )
        , test "the Started stack section holds its nine samples, and the Work section follows it" <|
            \_ ->
                shown
                    |> Query.children []
                    |> Expect.all
                        [ Query.index 26 >> Query.findAll [ tag "figure" ] >> Query.count (Expect.equal 9)
                        , Query.index 27 >> Query.has [ tag "h3", exactText "Work" ]
                        ]
        , test "the started by the scheduler sample is a started stack that names the bead it was started for" <|
            \_ ->
                shown
                    |> byCaption "started by the scheduler"
                    |> Query.find [ dataPiece "stack" ]
                    |> Query.find [ dataPart "started" ]
                    |> Expect.all
                        [ Query.find [ dataPart "started-label" ] >> Query.has [ exactText "started by the scheduler for dk-12" ]
                        , Query.hasNot [ dataPart "landing" ]
                        ]
        , test "the started, landing sample is a started stack that reads landing" <|
            \_ ->
                shown
                    |> byCaption "started, landing"
                    |> Query.find [ dataPiece "stack" ]
                    |> Query.find [ dataPart "started" ]
                    |> Expect.all
                        [ Query.find [ dataPart "started-label" ] >> Query.has [ exactText "started by docket" ]
                        , Query.find [ dataPart "landing" ] >> Query.has [ exactText "landing" ]
                        ]
        , test "the ended sample is a stack marked as ended" <|
            \_ ->
                shown
                    |> byCaption "ended"
                    |> Query.find [ dataPiece "stack" ]
                    |> Query.find [ dataPart "session-mark" ]
                    |> Expect.all
                        [ Query.has [ exactText "ended" ]
                        , Query.findAll [ tag "button" ] >> Query.count (Expect.equal 0)
                        ]
        , test "the replaced sample is a stack marked with the session that replaced it, its name a button" <|
            \_ ->
                shown
                    |> byCaption "replaced"
                    |> Query.find [ dataPiece "stack" ]
                    |> Query.find [ dataPart "session-mark" ]
                    |> Expect.all
                        [ Query.has [ exactText "replaced by " ]
                        , Query.find [ dataPart "successor" ] >> Query.has [ tag "button", exactText "session-b" ]
                        ]
        , test "the replaced, nowhere to go sample is marked with the same name and no button" <|
            \_ ->
                shown
                    |> byCaption "replaced, nowhere to go"
                    |> Query.find [ dataPiece "stack" ]
                    |> Query.find [ dataPart "session-mark" ]
                    |> Expect.all
                        [ Query.has [ exactText "replaced by session-b" ]
                        , Query.findAll [ tag "button" ] >> Query.count (Expect.equal 0)
                        ]
        , test "the remove asked sample is a stack asking whether to remove its session, with Yes and No" <|
            \_ ->
                shown
                    |> byCaption "remove asked"
                    |> Query.find [ dataPiece "stack" ]
                    |> Query.find [ dataPart "remove-question" ]
                    |> Expect.all
                        [ Query.has [ exactText "Remove session-a from the docket?" ]
                        , Query.findAll [ tag "button" ] >> linesRead [ "Yes", "No" ]
                        ]
        , describe "what a new started stack sample can send is the guide's one message, which changes nothing"
            (List.map
                (\( name, caption, control ) ->
                    test name <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> control
                                |> Event.simulate Event.click
                                |> Event.expect ()
                )
                [ ( "Send on started by the scheduler", "started by the scheduler", sendButton )
                , ( "Send on started, landing", "started, landing", sendButton )
                , ( "Send on ended", "ended", sendButton )
                , ( "Send on replaced", "replaced", sendButton )
                , ( "Send on replaced, nowhere to go", "replaced, nowhere to go", sendButton )
                , ( "Send on remove asked", "remove asked", sendButton )
                , ( "Remove on started by the scheduler", "started by the scheduler", Query.find [ dataPart "remove" ] )
                , ( "Remove on started, landing", "started, landing", Query.find [ dataPart "remove" ] )
                , ( "Remove on ended", "ended", Query.find [ dataPart "remove" ] )
                , ( "Remove on replaced", "replaced", Query.find [ dataPart "remove" ] )
                , ( "Remove on replaced, nowhere to go", "replaced, nowhere to go", Query.find [ dataPart "remove" ] )
                , ( "the successor's name", "replaced", Query.find [ dataPart "successor" ] )
                , ( "Yes", "remove asked", answerButton 0 )
                , ( "No", "remove asked", answerButton 1 )
                ]
            )
        ]


sendButton : Query.Single msg -> Query.Single msg
sendButton =
    Query.find [ dataPiece "send" ] >> Query.find [ tag "button" ]


{-| Yes, then No, under the question about removing a session.
-}
answerButton : Int -> Query.Single msg -> Query.Single msg
answerButton index =
    Query.find [ dataPart "remove-question" ] >> Query.findAll [ tag "button" ] >> Query.index index
