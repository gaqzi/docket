module Sessions.FirstPromptTest exposing (suite)

{-| The first prompt on the stack of a session docket started: whole when it is
one short line, else folded to its first line until the owner opens it, and open
for as long as the stack stands.
-}

import Connection.SnapshotReads as SnapshotReads
import Expect exposing (Expectation)
import Fixtures exposing (emptyBoard)
import Json.Decode as Decode
import Json.Encode as Encode
import Kit.RichText as RichText
import Main
import Page.Page as Page
import Sessions.LastMessages as LastMessages
import Sessions.Removing as Removing
import State.Snapshot as Snapshot exposing (Status(..))
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector as Selector
import TestPage exposing (apply, flags, viewing)
import TestQuery exposing (dataPart, openAttribute)
import Time


suite : Test
suite =
    describe "the first prompt on a stack"
        [ folded
        , whole
        , opened
        , beside
        , staying
        , forgotten
        , others
        , reloading
        , reported
        ]


folded : Test
folded =
    describe "a long first prompt"
        (test "starts folded to its first line under started by docket, with no You:"
            (\_ ->
                loaded [ prompted twoParagraphs ]
                    |> Expect.all
                        [ startedPart
                            >> Query.children []
                            >> Expect.all
                                [ Query.count (Expect.equal 2)
                                , Query.index 0 >> Query.has [ Selector.exactText "started by docket" ]
                                , Query.index 1 >> Query.has [ dataPart "first-prompt" ]
                                ]
                        , firstPrompt "s1" >> isClosed
                        , summary
                            >> Expect.all
                                [ Query.find [ dataPart "first-line" ] >> Query.has [ Selector.exactText "Fix the fonts" ]
                                , Query.hasNot [ Selector.text "Start with the headings" ]
                                , Query.hasNot [ Selector.exactText "Fold" ]
                                ]
                        , startedPart >> Query.hasNot [ Selector.text "You:" ]
                        ]
            )
            :: List.map
                (\row ->
                    test row.label <|
                        \_ ->
                            loaded [ prompted row.prompt ]
                                |> Expect.all
                                    [ firstPrompt "s1" >> isClosed
                                    , summary
                                        >> Query.find [ dataPart "first-line" ]
                                        >> Expect.all
                                            [ Query.has row.firstLine
                                            , Query.hasNot row.notInFirstLine
                                            ]
                                    , firstPrompt "s1" >> Query.find [ dataPart "rest" ] >> Query.has [ Selector.exactText row.rest ]
                                    ]
                )
                [ { label = "of one line of 201 characters is cut after 200, with an ellipsis"
                  , prompt = String.repeat 199 "a" ++ "bc"
                  , firstLine = [ Selector.text (String.repeat 199 "a" ++ "b"), Selector.text "…" ]
                  , notInFirstLine = [ Selector.text "bc" ]
                  , rest = String.repeat 199 "a" ++ "bc"
                  }
                , { label = "of two short lines shows the first"
                  , prompt = "Fix the fonts\nStart with the headings"
                  , firstLine = [ Selector.exactText "Fix the fonts" ]
                  , notInFirstLine = [ Selector.text "Start with the headings" ]
                  , rest = "Fix the fonts\nStart with the headings"
                  }
                , { label = "that starts with a slash command shows the command's line"
                  , prompt = "/majordomo plan it\n\nNow"
                  , firstLine = [ Selector.exactText "/majordomo plan it" ]
                  , notInFirstLine = [ Selector.text "Now" ]
                  , rest = "/majordomo plan it\n\nNow"
                  }
                , { label = "with blank lines around it folds to its first line with words, without them"
                  , prompt = "\n  \nFix the fonts\n\nStart with the headings\n\n  \n"
                  , firstLine = [ Selector.exactText "Fix the fonts" ]
                  , notInFirstLine = [ Selector.text "Start with the headings" ]
                  , rest = twoParagraphs
                  }
                , { label = "whose first line with words is indented keeps the indentation"
                  , prompt = "\n    - fix\n    - more\n"
                  , firstLine = [ Selector.exactText "    - fix" ]
                  , notInFirstLine = [ Selector.text "- more" ]
                  , rest = "    - fix\n    - more"
                  }
                , { label = "with HTML and markdown shows them as typed"
                  , prompt = markup
                  , firstLine = [ Selector.exactText "**Fix** <b>the</b> fonts" ]
                  , notInFirstLine = [ Selector.text "# Headings" ]
                  , rest = markup
                  }
                ]
        )


whole : Test
whole =
    describe "a first prompt of one short line is shown whole, with no fold mark and no You:"
        (List.map
            (\( label, prompt, shown ) ->
                test label <|
                    \_ ->
                        loaded [ prompted prompt ]
                            |> firstPrompt "s1"
                            |> Expect.all
                                [ Query.has [ Selector.exactText shown ]
                                , Query.findAll [ Selector.tag "details" ] >> Query.count (Expect.equal 0)
                                , Query.hasNot [ Selector.text "…" ]
                                , Query.hasNot [ Selector.text "You:" ]
                                ]
            )
            [ ( "at exactly 200 characters", String.repeat 199 "a" ++ "b", String.repeat 199 "a" ++ "b" )
            , ( "with a line break after it", "Fix the fonts\n", "Fix the fonts" )
            , ( "with empty lines before it", "\n\nFix the fonts", "Fix the fonts" )
            ]
        )


opened : Test
opened =
    describe "a folded first prompt"
        [ test "opened by the owner reads Fold in place of its first line, the whole prompt once below" <|
            \_ ->
                loaded [ prompted twoParagraphs ]
                    |> press True "s1"
                    |> Expect.all
                        [ firstPrompt "s1" >> isOpen
                        , summary
                            >> Expect.all
                                [ Query.has [ Selector.exactText "Fold" ]
                                , Query.findAll [ dataPart "first-line" ] >> Query.count (Expect.equal 0)
                                , Query.hasNot [ Selector.text "Fix the fonts" ]
                                , Query.hasNot [ Selector.text "Start with the headings" ]
                                ]
                        , firstPrompt "s1" >> Query.findAll [ dataPart "rest" ] >> Query.count (Expect.equal 1)
                        , firstPrompt "s1" >> Query.find [ dataPart "rest" ] >> Query.has [ Selector.exactText twoParagraphs ]
                        , startedPart >> Query.hasNot [ Selector.text "You:" ]
                        ]
        , test "opened shows HTML and markdown as typed" <|
            \_ ->
                loaded [ prompted markup ]
                    |> press True "s1"
                    |> firstPrompt "s1"
                    |> Expect.all
                        [ isOpen
                        , Query.find [ dataPart "rest" ] >> Query.has [ Selector.exactText markup ]
                        , Query.findAll [ Selector.tag "b" ] >> Query.count (Expect.equal 0)
                        , Query.findAll [ Selector.tag "strong" ] >> Query.count (Expect.equal 0)
                        ]
        , test "folded again by the owner shows only its first line" <|
            \_ ->
                loaded [ prompted twoParagraphs ]
                    |> press True "s1"
                    |> press False "s1"
                    |> Expect.all
                        [ firstPrompt "s1" >> isClosed
                        , summary
                            >> Expect.all
                                [ Query.find [ dataPart "first-line" ] >> Query.has [ Selector.exactText "Fix the fonts" ]
                                , Query.hasNot [ Selector.text "Start with the headings" ]
                                , Query.hasNot [ Selector.exactText "Fold" ]
                                ]
                        ]
        ]


beside : Test
beside =
    describe "what a stack says of its start stays beside a folded prompt, outside the fold"
        (List.map
            (\row ->
                test row.label <|
                    \_ ->
                        let
                            base : Snapshot.Session
                            base =
                                prompted twoParagraphs
                        in
                        loaded [ { base | scheduledFor = row.scheduledFor, landing = row.landing, landNote = row.landNote } ]
                            |> Expect.all
                                [ firstPrompt "s1" >> isClosed
                                , startedPart >> Query.find [ dataPart "started-label" ] >> Query.has [ Selector.exactText row.startedBy ]
                                , startedPart >> Query.findAll [ dataPart "landing" ] >> Query.count (Expect.equal (List.length row.note))
                                , startedPart >> Query.has (List.map Selector.text row.note)
                                , firstPrompt "s1" >> Query.hasNot [ Selector.text row.startedBy ]
                                ]
            )
            [ { label = "started by docket, landing", scheduledFor = Nothing, landing = True, landNote = Nothing, startedBy = "started by docket", note = [ "landing" ] }
            , { label = "started by docket, with a land note", scheduledFor = Nothing, landing = False, landNote = Just "restart failed", startedBy = "started by docket", note = [ "restart failed" ] }
            , { label = "started by the scheduler for a bead", scheduledFor = Just "al-e", landing = False, landNote = Nothing, startedBy = "started by the scheduler for al-e", note = [] }
            ]
        )


staying : Test
staying =
    describe "an opened first prompt stays open while its stack stands"
        (List.map
            (\( label, after ) ->
                test label <|
                    \_ ->
                        loaded [ prompted twoParagraphs ]
                            |> press True "s1"
                            |> apply after
                            |> firstPrompt "s1"
                            |> isOpen
            )
            [ ( "over a changes reply with the session still busy", [ changed 2 [ prompted twoParagraphs ] ] )
            , ( "over a whole board", [ TestPage.boardLoaded (boardOf 2 [ prompted twoParagraphs ]) ] )
            , ( "when the session goes idle", [ changed 2 [ idle (prompted twoParagraphs) ] ] )
            , ( "when the session goes idle and busy again", [ changed 2 [ idle (prompted twoParagraphs) ], changed 3 [ prompted twoParagraphs ] ] )
            , ( "when the session starts waiting and goes on", [ changed 2 [ waiting (prompted twoParagraphs) ], changed 3 [ prompted twoParagraphs ] ] )
            , ( "with its only thread parked", [ changed 2 [ withCards [ card Later "c1" ] (prompted twoParagraphs) ] ] )
            , ( "with its only thread answered and not sent", [ changed 2 [ withCards [ card Answered "c1" ] (prompted twoParagraphs) ] ] )
            , ( "while the owner goes to another tab and back", [ Page.TabOpened "work", Page.TabOpened "board" ] )
            , ( "over a board read while the owner is on another tab", [ Page.TabOpened "work", changed 2 [ prompted twoParagraphs ], Page.TabOpened "board" ] )
            ]
        )


forgotten : Test
forgotten =
    describe "a first prompt is folded again when its stack has been away and comes back"
        (List.map
            (\( label, away ) ->
                test label <|
                    \_ ->
                        loaded [ prompted twoParagraphs ]
                            |> press True "s1"
                            |> apply away
                            |> apply [ changed 3 [ withCards [ card Open "c2" ] (prompted twoParagraphs) ] ]
                            |> firstPrompt "s1"
                            |> isClosed
            )
            [ ( "after its last thread was sent", [ changed 2 [ withCards [ card Sent "c1" ] (prompted twoParagraphs) ] ] )
            , ( "after its last thread was withdrawn", [ changed 2 [ withCards [ card Withdrawn "c1" ] (prompted twoParagraphs) ] ] )
            , ( "after the session was removed", [ changed 2 [ removed (prompted twoParagraphs) ] ] )
            , ( "after a whole board without the session", [ TestPage.boardLoaded (boardOf 2 []) ] )
            ]
            ++ [ test "after the owner's Send took its last thread, before the next board" <|
                    \_ ->
                        let
                            opened_ : Page.Model
                            opened_ =
                                loaded [ withCards [ card Answered "c1" ] (prompted twoParagraphs) ]
                                    |> press True "s1"
                        in
                        opened_
                            |> stack "s1"
                            |> Query.find [ Selector.tag "button", Selector.containing [ Selector.exactText "Send 1 answer" ] ]
                            |> Event.simulate Event.click
                            |> Event.toResult
                            |> Result.map
                                (\send ->
                                    apply
                                        [ send
                                        , TestPage.replyLanded "page-1:1" 2
                                        , changed 2 [ withCards [ card Sent "c1", card Open "c2" ] (prompted twoParagraphs) ]
                                        ]
                                        opened_
                                        |> firstPrompt "s1"
                                        |> isClosed
                                )
                            |> Result.withDefault (Expect.fail "the stack has no Send 1 answer")
               , test "after the owner's Remove, which docket refused" <|
                    \_ ->
                        let
                            asked : Page.Model
                            asked =
                                loaded [ prompted twoParagraphs ]
                                    |> press True "s1"
                                    |> apply [ Page.RemovingMsg (Removing.RemovePressed "s1") ]
                        in
                        asked
                            |> stack "s1"
                            |> Query.find [ Selector.tag "button", Selector.containing [ Selector.exactText "Yes" ] ]
                            |> Event.simulate Event.click
                            |> Event.toResult
                            |> Result.map
                                (\yes ->
                                    apply
                                        [ yes
                                        , TestPage.replyRefused "page-1:1" "unknown session s1"
                                        , changed 2 [ prompted twoParagraphs ]
                                        ]
                                        asked
                                        |> firstPrompt "s1"
                                        |> isClosed
                                )
                            |> Result.withDefault (Expect.fail "the stack does not ask to be removed")
               ]
        )


others : Test
others =
    describe "opening or folding a first prompt"
        [ test "leaves another session's prompt folded" <|
            \_ ->
                loaded [ prompted twoParagraphs, second ]
                    |> press True "s1"
                    |> Expect.all
                        [ firstPrompt "s1" >> isOpen
                        , firstPrompt "s2" >> isClosed
                        ]
        , test "leaves another session's prompt open" <|
            \_ ->
                loaded [ prompted twoParagraphs, second ]
                    |> press True "s1"
                    |> press True "s2"
                    |> press False "s1"
                    |> Expect.all
                        [ firstPrompt "s1" >> isClosed
                        , firstPrompt "s2" >> isOpen
                        ]
        , test "leaves the last messages on the Work tab folded" <|
            \_ ->
                let
                    model : Page.Model
                    model =
                        loaded [ idleWithMessages ]
                            |> press True "s1"
                in
                model
                    |> Expect.all
                        [ firstPrompt "s1" >> isOpen
                        , apply [ Page.TabOpened "work" ]
                            >> viewing
                            >> Query.find [ dataPart "last-prompt" ]
                            >> isClosed
                        , apply [ Page.TabOpened "work" ]
                            >> viewing
                            >> Query.find [ dataPart "last-response" ]
                            >> isClosed
                        ]
        , test "leaves the last messages opened on the Work tab open" <|
            \_ ->
                loaded [ idleWithMessages ]
                    |> apply
                        [ Page.TabOpened "work"
                        , Page.LastMessagesMsg (LastMessages.LastMessageToggled "s1" "last-prompt" True)
                        , Page.LastMessagesMsg (LastMessages.LastMessageToggled "s1" "last-response" True)
                        , Page.TabOpened "board"
                        ]
                    |> press True "s1"
                    |> Expect.all
                        [ firstPrompt "s1" >> isOpen
                        , press False "s1"
                            >> Expect.all
                                [ firstPrompt "s1" >> isClosed
                                , apply [ Page.TabOpened "work" ]
                                    >> viewing
                                    >> Query.find [ dataPart "last-prompt" ]
                                    >> isOpen
                                , apply [ Page.TabOpened "work" ]
                                    >> viewing
                                    >> Query.find [ dataPart "last-response" ]
                                    >> isOpen
                                ]
                        ]
        ]


reloading : Test
reloading =
    test "an opened first prompt is folded again after a reload" <|
        \_ ->
            let
                model : Page.Model
                model =
                    loaded [ prompted twoParagraphs ]
            in
            case toggle True "s1" model of
                Ok msg ->
                    Main.init
                        { flags
                            | page = "page-2"
                            , unsent = Just (Encode.encode 0 (Encode.list identity (List.foldl TestPage.storageWrite [] (Main.unsentWritesFor model msg))))
                        }
                        |> Tuple.first
                        |> apply [ TestPage.boardLoaded (boardOf 1 [ prompted twoParagraphs ]) ]
                        |> firstPrompt "s1"
                        |> isClosed

                Err why ->
                    Expect.fail why


reported : Test
reported =
    describe "in a report"
        [ test "filed while a first prompt is open, it is shown open" <|
            \_ ->
                loaded [ prompted twoParagraphs ]
                    |> press True "s1"
                    |> reread
                    |> Result.map (firstPrompt "s1" >> isOpen)
                    |> Result.withDefault (Expect.fail "the encoded model did not decode")
        , test "saved with no open message, as before this story, it opens with the prompt folded" <|
            \_ ->
                loaded [ prompted twoParagraphs ]
                    |> Page.encodeModel
                    |> Decode.decodeValue (Decode.keyValuePairs Decode.value)
                    |> Result.map (List.filter (\( name, _ ) -> name /= "openMessages") >> Encode.object)
                    |> Result.andThen (Decode.decodeValue Page.modelDecoder)
                    |> Result.map (firstPrompt "s1" >> isClosed)
                    |> Result.withDefault (Expect.fail "the saved page did not decode")
        ]


reread : Page.Model -> Result Decode.Error Page.Model
reread =
    Page.encodeModel >> Decode.decodeValue Page.modelDecoder



-- THE SNAPSHOT


twoParagraphs : String
twoParagraphs =
    "Fix the fonts\n\nStart with the headings"


markup : String
markup =
    "**Fix** <b>the</b> fonts\n# Headings"


{-| s1 "Fix fonts", busy, started by docket with this first prompt, with the open
thread c1.
-}
prompted : String -> Snapshot.Session
prompted prompt =
    let
        base : Snapshot.Session
        base =
            Fixtures.session [ card Open "c1" ]
    in
    { base | name = Just "Fix fonts", firstPrompt = Just prompt }


second : Snapshot.Session
second =
    let
        base : Snapshot.Session
        base =
            prompted twoParagraphs
    in
    { base | session = "s2", name = Just "Fix footers", cards = [ card Open "c9" ] }


card : Status -> String -> Snapshot.Card
card status cardId =
    let
        base : Snapshot.Card
        base =
            Fixtures.card
    in
    { base | id = cardId, status = status }


withCards : List Snapshot.Card -> Snapshot.Session -> Snapshot.Session
withCards cards session =
    { session | cards = cards }


idle : Snapshot.Session -> Snapshot.Session
idle session =
    { session | idleSince = Just (Time.millisToPosix 1798195320000) }


{-| s1 idle, with a long first prompt and both last messages on its Work line.
-}
idleWithMessages : Snapshot.Session
idleWithMessages =
    let
        base : Snapshot.Session
        base =
            idle (prompted twoParagraphs)
    in
    { base
        | lastPrompt = Just "Two things:\nthe header"
        , lastMessageDoc = [ RichText.Paragraph [ RichText.Text "Done." ], RichText.Paragraph [ RichText.Text "Both." ] ]
    }


waiting : Snapshot.Session -> Snapshot.Session
waiting session =
    { session | waiting = Just { waitingFor = "permission prompt", message = "May I?", messageDoc = RichText.fromText "May I?" } }


removed : Snapshot.Session -> Snapshot.Session
removed session =
    { session | cards = [], removed = True }


boardOf : Int -> List Snapshot.Session -> Snapshot.Snapshot
boardOf seq sessions =
    { emptyBoard | seq = seq, sessions = sessions }


changed : Int -> List Snapshot.Session -> Page.Msg
changed seq sessions =
    TestPage.boardChanged (boardOf seq sessions)



-- THE PAGE


loaded : List Snapshot.Session -> Page.Model
loaded sessions =
    apply
        [ Page.SnapshotReadsMsg (SnapshotReads.ClockRead 0)
        , TestPage.boardLoaded (boardOf 1 sessions)
        , Page.SnapshotReadsMsg (SnapshotReads.ReplyTimed (Time.millisToPosix 1798207140000))
        ]
        TestPage.fresh


stack : String -> Page.Model -> Query.Single Page.Msg
stack session =
    viewing >> Query.find [ Selector.id ("stack-" ++ session) ]


{-| What s1's stack says of its start.
-}
startedPart : Page.Model -> Query.Single Page.Msg
startedPart =
    stack "s1" >> Query.find [ dataPart "started" ]


firstPrompt : String -> Page.Model -> Query.Single Page.Msg
firstPrompt session =
    stack session >> Query.find [ dataPart "first-prompt" ]


summary : Page.Model -> Query.Single Page.Msg
summary =
    firstPrompt "s1" >> Query.find [ Selector.tag "summary" ]


{-| What the first prompt's fold sends when it is opened or closed.
-}
toggle : Bool -> String -> Page.Model -> Result String Page.Msg
toggle open session =
    firstPrompt session
        >> Query.find [ Selector.tag "details" ]
        >> Event.simulate (Event.custom "toggle" (Encode.object [ ( "target", Encode.object [ ( "open", Encode.bool open ) ] ) ]))
        >> Event.toResult


{-| The page after that fold was opened or closed, unchanged when it sends
nothing.
-}
press : Bool -> String -> Page.Model -> Page.Model
press open session model =
    toggle open session model
        |> Result.map (\msg -> apply [ msg ] model)
        |> Result.withDefault model


isOpen : Query.Single msg -> Expectation
isOpen =
    Query.findAll [ Selector.tag "details", openAttribute ] >> Query.count (Expect.equal 1)


isClosed : Query.Single msg -> Expectation
isClosed =
    Expect.all
        [ Query.findAll [ Selector.tag "details" ] >> Query.count (Expect.equal 1)
        , Query.findAll [ openAttribute ] >> Query.count (Expect.equal 0)
        ]
