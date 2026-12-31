module Page.KeyHintsTest exposing (suite)

import Expect
import Fixtures exposing (card, emptyBoard, emptyDetail)
import Json.Decode as Decode
import Json.Encode as Encode
import Kit.RichText as RichText
import Page.KeyList as KeyList
import Page.Modals as Modals
import Page.Page as Page
import Reports.Reporter as Reporter
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (class, containing, id, tag, text)
import TestPage exposing (apply, update, viewing)
import TestQuery exposing (dataPart, dataPiece, dataState)
import Threads.Threads as Threads
import Threads.ThreadsFixtures exposing (appliedTo, keyListOf, keycapOf, session, sessionIn, viewAfter, viewingSessions, withBoard)


suite : Test
suite =
    describe "KeyHints"
        [ test "the focused card's options carry the letters a, b, c, d in order, and an unfocused card none" <|
            \_ ->
                viewAfter
                    [ TestPage.boardLoaded
                        { emptyBoard
                            | sessions =
                                [ session
                                    [ { card | id = "c1", options = [ "one", "two", "three", "four" ] }
                                    , { card | id = "c2", options = [ "five", "six" ] }
                                    ]
                                ]
                        }
                    , Page.ThreadsMsg (Threads.CardFocused "c1")
                    ]
                    |> Expect.all
                        [ Query.find [ id "card-c1" ]
                            >> Query.find [ class "options" ]
                            >> Query.findAll [ tag "button" ]
                            >> Expect.all
                                [ Query.index 0 >> Query.has [ containing [ keycapOf "a" ] ]
                                , Query.index 1 >> Query.has [ containing [ keycapOf "b" ] ]
                                , Query.index 2 >> Query.has [ containing [ keycapOf "c" ] ]
                                , Query.index 3 >> Query.has [ containing [ keycapOf "d" ] ]
                                ]
                        , Query.find [ id "card-c2" ] >> Query.findAll [ dataPiece "keycap" ] >> Query.count (Expect.equal 0)
                        ]
        , test "the focused card's stack shows S-s in its Send button and no h l in its header, another stack shows no keycap" <|
            \_ ->
                viewAfter
                    [ TestPage.boardLoaded
                        { emptyBoard
                            | sessions =
                                [ sessionIn "s1" "/work/p" [ { card | id = "c1" } ]
                                , sessionIn "s2" "/work/q" [ { card | id = "c2" } ]
                                ]
                        }
                    , Page.ThreadsMsg (Threads.CardFocused "c1")
                    ]
                    |> Query.findAll [ dataPiece "stack" ]
                    |> Expect.all
                        [ Query.index 0 >> Query.hasNot [ dataPart "stack-keys" ]
                        , Query.index 0 >> Query.find [ dataPiece "send" ] >> Query.has [ containing [ keycapOf "S-s" ] ]
                        , Query.index 1 >> Query.findAll [ dataPiece "keycap" ] >> Query.count (Expect.equal 0)
                        ]
        , test "with no card focused the Start here card and its stack header show no keycap, only the keys hint and the start and Report buttons do" <|
            \_ ->
                viewingSessions
                    [ sessionIn "s1" "/work/p" [ { card | id = "c1" }, { card | id = "c2" } ]
                    , sessionIn "s2" "/work/q" [ { card | id = "c3" } ]
                    ]
                    |> Expect.all
                        [ Query.findAll [ dataPiece "keycap" ] >> Query.count (Expect.equal 3)
                        , Query.find [ dataPart "keys-hint" ] >> Query.has [ containing [ keycapOf "?" ] ]
                        , Query.find [ id "start-button" ] >> Query.has [ containing [ keycapOf "S-n" ] ]
                        , Query.find [ id "report-button" ] >> Query.has [ containing [ keycapOf "~" ] ]
                        , Query.find [ id "card-c1" ] >> Query.hasNot [ dataPart "move-keys" ]
                        , Query.find [ id "card-c1" ] >> Query.findAll [ dataPiece "keycap" ] >> Query.count (Expect.equal 0)
                        , Query.find [ id "card-c2" ] >> Query.findAll [ dataPiece "keycap" ] >> Query.count (Expect.equal 0)
                        , Query.findAll [ dataPiece "stack" ]
                            >> Expect.all
                                [ Query.index 0 >> Query.has [ dataState "inactive" ]
                                , Query.index 0 >> Query.hasNot [ dataPart "active-label" ]
                                , Query.index 0 >> Query.hasNot [ dataPart "stack-keys" ]
                                , Query.index 0 >> Query.find [ dataPiece "send" ] >> Query.hasNot [ dataPiece "keycap" ]
                                , Query.index 1 >> Query.has [ dataState "inactive" ]
                                , Query.index 1 >> Query.findAll [ dataPiece "keycap" ] >> Query.count (Expect.equal 0)
                                ]
                        ]
        , test "after j focuses the Start here card its stack is active with S-s and no h l" <|
            \_ ->
                viewAfter
                    [ TestPage.boardLoaded
                        { emptyBoard
                            | sessions =
                                [ sessionIn "s1" "/work/p" [ { card | id = "c1" }, { card | id = "c2" } ]
                                , sessionIn "s2" "/work/q" [ { card | id = "c3" } ]
                                ]
                        }
                    , Page.ThreadsMsg (Threads.CardFocused "c1")
                    ]
                    |> Query.findAll [ dataPiece "stack" ]
                    |> Expect.all
                        [ Query.index 0 >> Query.has [ dataState "active", dataPart "active-label" ]
                        , Query.index 0 >> Query.hasNot [ dataPart "stack-keys" ]
                        , Query.index 0 >> Query.find [ dataPiece "send" ] >> Query.has [ containing [ keycapOf "S-s" ] ]
                        , Query.index 1 >> Query.findAll [ dataPiece "keycap" ] >> Query.count (Expect.equal 0)
                        ]
        , test "a card being typed in shows only the Enter and Esc hints, and its stack shows no h l or S-s" <|
            \_ ->
                viewAfter
                    [ TestPage.boardLoaded { emptyBoard | sessions = [ session [ { card | id = "c1" } ] ] }
                    , Page.ThreadsMsg (Threads.CardFocused "c1")
                    , Page.ThreadsMsg (Threads.FieldFocused "c1")
                    ]
                    |> Expect.all
                        [ Query.find [ id "card-c1" ] >> Query.findAll [ dataPiece "keycap" ] >> Query.count (Expect.equal 2)
                        , Query.find [ id "card-c1" ] >> Query.find [ dataPart "hint", containing [ keycapOf "Enter" ] ] >> Query.has [ text "use" ]
                        , Query.find [ id "card-c1" ] >> Query.find [ dataPart "hint", containing [ keycapOf "Esc" ] ] >> Query.has [ text "leave" ]
                        , Query.find [ dataPiece "stack" ] >> Query.has [ dataState "active", dataPart "active-label" ]
                        , Query.find [ dataPiece "stack" ] >> Query.hasNot [ dataPart "stack-keys" ]
                        , Query.find [ dataPiece "send" ] >> Query.hasNot [ dataPiece "keycap" ]
                        ]
        , test "the stack has S-s again, and still no h l, once the field is left" <|
            \_ ->
                viewAfter
                    [ TestPage.boardLoaded { emptyBoard | sessions = [ session [ { card | id = "c1" } ] ] }
                    , Page.ThreadsMsg (Threads.CardFocused "c1")
                    , Page.ThreadsMsg (Threads.FieldFocused "c1")
                    , Page.ThreadsMsg (Threads.TypingLeft "c1")
                    ]
                    |> Expect.all
                        [ Query.hasNot [ dataPart "stack-keys" ]
                        , Query.find [ dataPiece "send" ] >> Query.has [ containing [ keycapOf "S-s" ] ]
                        ]
        , test "the focused card's option with its own details shows S- and its letter" <|
            \_ ->
                viewAfter
                    [ TestPage.boardLoaded
                        { emptyBoard
                            | sessions =
                                [ session
                                    [ { card
                                        | id = "c1"
                                        , options = [ "one", "two" ]
                                        , details = [ { emptyDetail | title = "Why two", body = "Because.", bodyDoc = RichText.fromText "Because.", option = Just "two" } ]
                                      }
                                    ]
                                ]
                        }
                    , Page.ThreadsMsg (Threads.CardFocused "c1")
                    ]
                    |> Query.find [ id "card-c1" ]
                    |> Query.find [ class "options" ]
                    |> Query.findAll [ tag "button" ]
                    |> Expect.all
                        [ Query.index 0 >> Query.hasNot [ containing [ keycapOf "S-a" ] ]
                        , Query.index 1 >> Query.has [ containing [ keycapOf "b" ], containing [ keycapOf "S-b" ] ]
                        ]
        , describe "the key list and the keys hint"
            [ test "the page starts with the key list closed and no key-list piece" <|
                \_ ->
                    Expect.all
                        [ \m -> keyListOf m |> Expect.equal (Ok False)
                        , \m -> viewing m |> Query.hasNot [ dataPiece "key-list" ]
                        ]
                        TestPage.fresh
            , test "KeyListToggled opens the list, and a second one closes it" <|
                \_ ->
                    Expect.all
                        [ \m -> keyListOf (update (Page.KeyListMsg KeyList.KeyListToggled) m) |> Expect.equal (Ok True)
                        , \m -> keyListOf (apply [ Page.KeyListMsg KeyList.KeyListToggled, Page.KeyListMsg KeyList.KeyListToggled ] m) |> Expect.equal (Ok False)
                        ]
                        TestPage.fresh
            , test "KeyListClosed closes an open list and leaves a closed one closed" <|
                \_ ->
                    Expect.all
                        [ \m -> keyListOf (apply [ Page.KeyListMsg KeyList.KeyListToggled, Page.KeyListMsg KeyList.KeyListClosed ] m) |> Expect.equal (Ok False)
                        , \m -> keyListOf (apply [ Page.KeyListMsg KeyList.KeyListClosed ] m) |> Expect.equal (Ok False)
                        ]
                        TestPage.fresh
            , test "an open list draws the key-list piece" <|
                \_ ->
                    viewAfter [ Page.KeyListMsg KeyList.KeyListToggled ]
                        |> Query.has [ dataPiece "key-list" ]
            , test "the Close button of the list produces KeyListClosed" <|
                \_ ->
                    viewAfter [ Page.KeyListMsg KeyList.KeyListToggled ]
                        |> Query.find [ dataPiece "key-list" ]
                        |> Query.find [ dataPart "close" ]
                        |> Event.simulate Event.click
                        |> Event.expect (Page.KeyListMsg KeyList.KeyListClosed)
            , test "an open list stays open when the card keys act" <|
                \_ ->
                    appliedTo [ Page.KeyListMsg KeyList.KeyListToggled, Page.ThreadsMsg (Threads.CardFocused "c1"), Page.ThreadsMsg (Threads.CardMoved "c1") ]
                        |> keyListOf
                        |> Expect.equal (Ok True)
            , test "an open list is encoded as keyList true and a closed one as false" <|
                \_ ->
                    Expect.all
                        [ \_ -> keyListOf (appliedTo [ Page.KeyListMsg KeyList.KeyListToggled ]) |> Expect.equal (Ok True)
                        , \_ -> keyListOf withBoard |> Expect.equal (Ok False)
                        ]
                        ()
            , test "encodeModel and modelDecoder bring back an open list" <|
                \_ ->
                    appliedTo [ Page.KeyListMsg KeyList.KeyListToggled ]
                        |> Page.encodeModel
                        |> Decode.decodeValue Page.modelDecoder
                        |> Result.map keyListOf
                        |> Expect.equal (Ok (Ok True))
            , test "a page saved without keyList decodes to a closed list" <|
                \_ ->
                    Page.encodeModel (appliedTo [ Page.KeyListMsg KeyList.KeyListToggled ])
                        |> Decode.decodeValue (Decode.keyValuePairs Decode.value)
                        |> Result.map (List.filter (\( name, _ ) -> name /= "keyList") >> Encode.object)
                        |> Result.withDefault Encode.null
                        |> Decode.decodeValue Page.modelDecoder
                        |> Result.map keyListOf
                        |> Expect.equal (Ok (Ok False))
            , test "update records KeyListToggled and KeyListClosed in order" <|
                \_ ->
                    apply [ Page.KeyListMsg KeyList.KeyListToggled, Page.KeyListMsg KeyList.KeyListClosed ] TestPage.fresh
                        |> Page.messages
                        |> Expect.equal [ "KeyListToggled", "KeyListClosed" ]
            , describe "one Escape closes one thing: the key list, then the bead, then the report box"
                (List.map
                    (\row ->
                        test row.name <|
                            \_ ->
                                appliedTo (row.open ++ [ Page.EscapePressed ])
                                    |> openThingsOf
                                    |> Expect.equal row.left
                    )
                    [ { name = "with a bead and the report box open, the bead closes and the report keeps its text"
                      , open = reportTyped ++ [ beadOpened ]
                      , left = { keyList = False, bead = False, report = Just "The total is off by one", file = False }
                      }
                    , { name = "with the key list, a bead and the report box open, the key list closes"
                      , open = reportTyped ++ [ beadOpened, Page.KeyListMsg KeyList.KeyListToggled ]
                      , left = { keyList = False, bead = True, report = Just "The total is off by one", file = False }
                      }
                    , { name = "with the key list and the report box open, the key list closes"
                      , open = reportTyped ++ [ Page.KeyListMsg KeyList.KeyListToggled ]
                      , left = { keyList = False, bead = False, report = Just "The total is off by one", file = False }
                      }
                    , { name = "with the key list and a bead open, the key list closes"
                      , open = [ beadOpened, Page.KeyListMsg KeyList.KeyListToggled ]
                      , left = { keyList = False, bead = True, report = Nothing, file = False }
                      }
                    , { name = "with a bead alone open, the bead closes"
                      , open = [ beadOpened ]
                      , left = { keyList = False, bead = False, report = Nothing, file = False }
                      }
                    , { name = "with the report box alone open, the box closes"
                      , open = reportTyped
                      , left = { keyList = False, bead = False, report = Nothing, file = False }
                      }
                    , { name = "with the key list and a file panel open, the key list closes"
                      , open = [ Page.ModalsMsg (Modals.FileOpened "s1" "web/cart.go" Nothing), Page.KeyListMsg KeyList.KeyListToggled ]
                      , left = { keyList = False, bead = False, report = Nothing, file = True }
                      }
                    ]
                )
            , test "the keys hint shows with nothing focused, with the keycap ? and the text keys" <|
                \_ ->
                    viewingSessions [ session [ card ] ]
                        |> Query.find [ dataPart "keys-hint" ]
                        |> Expect.all
                            [ Query.has [ containing [ keycapOf "?" ] ]
                            , Query.has [ text "keys" ]
                            ]
            , test "the keys hint shows with a card focused" <|
                \_ ->
                    viewAfter
                        [ TestPage.boardLoaded { emptyBoard | sessions = [ session [ card ] ] }
                        , Page.ThreadsMsg (Threads.CardFocused "c1")
                        ]
                        |> Query.has [ dataPart "keys-hint" ]
            , test "the keys hint is gone while typing in an answer field, and back once the field is left" <|
                \_ ->
                    Expect.all
                        [ \_ ->
                            viewAfter
                                [ TestPage.boardLoaded { emptyBoard | sessions = [ session [ card ] ] }
                                , Page.ThreadsMsg (Threads.CardFocused "c1")
                                , Page.ThreadsMsg (Threads.FieldFocused "c1")
                                ]
                                |> Query.hasNot [ dataPart "keys-hint" ]
                        , \_ ->
                            viewAfter
                                [ TestPage.boardLoaded { emptyBoard | sessions = [ session [ card ] ] }
                                , Page.ThreadsMsg (Threads.CardFocused "c1")
                                , Page.ThreadsMsg (Threads.FieldFocused "c1")
                                , Page.ThreadsMsg (Threads.TypingLeft "c1")
                                ]
                                |> Query.has [ dataPart "keys-hint" ]
                        ]
                        ()
            , test "the keys hint is gone while the report box is open, and back once it is closed" <|
                \_ ->
                    Expect.all
                        [ \_ -> viewAfter [ Page.ReporterMsg Reporter.ReportOpened ] |> Query.hasNot [ dataPart "keys-hint" ]
                        , \_ -> viewAfter [ Page.ReporterMsg Reporter.ReportOpened, Page.ReporterMsg Reporter.ReportClosed ] |> Query.has [ dataPart "keys-hint" ]
                        ]
                        ()
            ]
        ]


reportTyped : List Page.Msg
reportTyped =
    [ Page.ReporterMsg Reporter.ReportOpened, Page.ReporterMsg (Reporter.ReportTyped "The total is off by one") ]


beadOpened : Page.Msg
beadOpened =
    Page.ModalsMsg (Modals.BeadOpened "bl-3.1" "/work/blog")


{-| What Escape can close, with the report box's text while it is open.
-}
openThingsOf : Page.Model -> { keyList : Bool, bead : Bool, report : Maybe String, file : Bool }
openThingsOf m =
    { keyList = m.keyList
    , bead = m.modals.bead /= Nothing
    , report = Maybe.map .text m.reporter.reporter
    , file = m.modals.file /= Nothing
    }
