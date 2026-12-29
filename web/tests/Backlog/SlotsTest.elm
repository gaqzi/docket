module Backlog.SlotsTest exposing (suite)

{-| The scheduler's field "Slots" on the Backlog section, driven through the
page: where it stands, what typing and the change event show and send, and what
docket then says of it.
-}

import Connection.Requests as Requests
import Expect exposing (Expectation)
import Fixtures
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Page.Page as Page
import State.Snapshot as Snapshot
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector as Selector
import TestPage exposing (apply, flags, viewing)
import TestQuery exposing (dataPart, dataPiece)
import Threads.Threads as Threads


suite : Test
suite =
    describe "the scheduler's field \"Slots\""
        [ describe "stands with the number that holds and its range, and no button of its own"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            apply [ loaded { start | on = row.on, of_ = row.of_, cores = row.cores }, Page.TabOpened "backlog" ] TestPage.fresh
                                |> viewing
                                |> Query.find [ dataPiece "scheduler" ]
                                |> Expect.all
                                    [ Query.findAll [ Selector.tag "button" ] >> Query.count (Expect.equal 1)
                                    , Query.find [ dataPart "slots" ]
                                        >> Expect.all
                                            [ Query.find [ Selector.tag "label" ]
                                                >> Expect.all
                                                    [ Query.has [ Selector.text "Slots" ]
                                                    , Query.findAll [ Selector.tag "input" ] >> Query.count (Expect.equal 1)
                                                    ]
                                            , Query.find [ Selector.tag "input" ]
                                                >> Query.has
                                                    [ Selector.attribute (Html.Attributes.type_ "number")
                                                    , Selector.attribute (Html.Attributes.min "0")
                                                    , Selector.attribute (Html.Attributes.max row.max)
                                                    , Selector.attribute (Html.Attributes.value row.value)
                                                    ]
                                            , Query.has [ Selector.exactText row.range ]
                                            , Query.findAll [ Selector.tag "button" ] >> Query.count (Expect.equal 0)
                                            ]
                                    ]
                )
                [ { name = "with the scheduler on, on 16 cores", on = True, of_ = 3, cores = 16, value = "3", max = "16", range = "0 to 16" }
                , { name = "with the scheduler off, on 1 core", on = False, of_ = 1, cores = 1, value = "1", max = "1", range = "0 to 1" }
                ]
            )
        , test "stands under the switch and before the next bead" <|
            \_ ->
                apply [ loaded { start | next = True }, Page.TabOpened "backlog" ] TestPage.fresh
                    |> viewing
                    |> Query.find [ dataPiece "scheduler" ]
                    |> Query.children []
                    |> Expect.all
                        [ Query.index -2 >> Query.has [ dataPart "slots" ]
                        , Query.index -1 >> Query.has [ dataPart "next" ]
                        ]
        , describe "is drawn only when the snapshot has slots"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            apply (row.msgs ++ [ Page.TabOpened "backlog" ]) TestPage.fresh
                                |> viewing
                                |> Query.findAll [ dataPart "slots" ]
                                |> Query.count (Expect.equal row.count)
                )
                [ { name = "drawn with them", msgs = [ loaded start ], count = 1 }
                , { name = "not drawn without them, as on a snapshot saved before", msgs = [ TestPage.boardLoaded Fixtures.board ], count = 0 }
                ]
            )
        , describe "takes in a whole snapshot that differs only in its slots"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            apply [ loaded start, Page.TabOpened "backlog", loaded row.next ] TestPage.fresh
                                |> fieldShows row.want
                )
                [ { name = "in the number that holds", next = { start | of_ = 5 }, want = { plain | value = "5" } }
                , { name = "in the cores", next = { start | cores = 8 }, want = { plain | max = "8" } }
                ]
            )
        , test "is kept by the saved page when the scheduler is off with no runs" <|
            \_ ->
                apply [ loaded start, Page.TabOpened "backlog" ] TestPage.fresh
                    |> saved (fieldShows plain)
        , test "typing sends nothing before the change event, which sends the number once" <|
            \_ ->
                let
                    before : Page.Model
                    before =
                        apply [ loaded start, Page.TabOpened "backlog" ] TestPage.fresh

                    afterOne : Page.Model
                    afterOne =
                        typed "1" before

                    afterTwelve : Page.Model
                    afterTwelve =
                        typed "12" afterOne
                in
                Expect.all
                    [ \_ -> requestsOnInput "1" before |> Expect.equal []
                    , \_ -> requestsOnInput "12" afterOne |> Expect.equal []
                    , \_ -> requestsOnChange "12" afterTwelve |> Expect.equal (Ok [ slotsRequest "page-1" 1 12 ])
                    ]
                    ()
        , describe "takes the lowest and the highest number it can, sending it with no text"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            let
                                before : Page.Model
                                before =
                                    apply [ loaded start, Page.TabOpened "backlog" ] TestPage.fresh
                                        |> typed row.text
                            in
                            Expect.all
                                [ \_ -> requestsOnChange row.text before |> Expect.equal (Ok [ slotsRequest "page-1" 1 row.sent ])
                                , \_ -> fieldShows { plain | value = row.text, unsent = True } (changed row.text before)
                                ]
                                ()
                )
                [ { name = "0", text = "0", sent = 0 }
                , { name = "the number of cores", text = "16", sent = 16 }
                ]
            )
        , describe "a number that cannot be right stays in the field with why, and nothing is sent"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            let
                                before : Page.Model
                                before =
                                    apply [ loaded { start | cores = row.cores }, Page.TabOpened "backlog" ] TestPage.fresh
                                        |> typed row.text
                            in
                            Expect.all
                                [ \_ -> requestsOnChange row.text before |> Expect.equal (Ok [])
                                , \_ -> fieldShows { value = row.text, max = row.max, unsent = False, refused = Just row.refused } (changed row.text before)
                                ]
                                ()
                )
                [ { name = "one over the cores", text = "17", cores = 16, max = "16", refused = notFrom16 }
                , { name = "one over the cores of a smaller machine", text = "9", cores = 8, max = "8", refused = "Not applied: a whole number from 0 to 8. 3 holds." }
                , { name = "below 0", text = "-1", cores = 16, max = "16", refused = notFrom16 }
                , { name = "a fraction", text = "2.5", cores = 16, max = "16", refused = notFrom16 }
                , { name = "empty", text = "", cores = 16, max = "16", refused = notFrom16 }
                ]
            )
        , test "a number out of range has no text while it is only typed" <|
            \_ ->
                apply [ loaded start, Page.TabOpened "backlog" ] TestPage.fresh
                    |> typed "17"
                    |> fieldShows { plain | value = "17" }
        , test "a number set shows at once, marked, and is sent until docket takes it" <|
            \_ ->
                let
                    before : Page.Model
                    before =
                        apply [ loaded start, Page.TabOpened "backlog" ] TestPage.fresh
                            |> typed "12"

                    set : Page.Model
                    set =
                        changed "12" before

                    taken : Page.Model
                    taken =
                        apply [ landed 1 2 ] set
                in
                Expect.all
                    [ \_ -> fieldShows { plain | value = "12", unsent = True } set
                    , \_ -> syncLine (Just "Sending 1 change…") set
                    , \_ -> Main.requestsFor (apply [ TestPage.replyFailed "page-1:1" ] set) Page.RetryTicked |> Expect.equal [ slotsRequest "page-1" 1 12 ]
                    , \_ -> fieldShows { plain | value = "12" } taken
                    , \_ -> syncLine Nothing taken
                    , \_ -> fieldShows { plain | value = "12" } (apply [ boardChanged { start | seq = 2, of_ = 12 } ] taken)
                    , \_ -> fieldShows { plain | value = "5" } (apply [ boardChanged { start | seq = 2, of_ = 12 }, boardChanged { start | seq = 3, of_ = 5 } ] taken)
                    ]
                    ()
        , test "a number not yet taken is shown over a board with another" <|
            \_ ->
                apply [ loaded start, Page.TabOpened "backlog" ] TestPage.fresh
                    |> typed "12"
                    |> changed "12"
                    |> apply [ boardChanged { start | seq = 2, of_ = 5 } ]
                    |> fieldShows { plain | value = "12", unsent = True }
        , test "of two numbers set the newer is shown, marked until both are taken, and is sent after the first" <|
            \_ ->
                apply [ loaded start, Page.TabOpened "backlog" ] TestPage.fresh
                    |> typed "12"
                    |> changed "12"
                    |> typed "5"
                    |> changed "5"
                    |> Expect.all
                        [ fieldShows { plain | value = "5", unsent = True }
                        , \m -> Main.requestsFor m (landed 1 2) |> Expect.equal [ slotsRequest "page-1" 2 5, Requests.boardRequest "page-1" 1 Nothing ]
                        , apply [ landed 1 2 ] >> fieldShows { plain | value = "5", unsent = True }
                        ]
        , test "undo never takes a number set back" <|
            \_ ->
                apply [ loaded start, Page.TabOpened "backlog" ] TestPage.fresh
                    |> typed "12"
                    |> changed "12"
                    |> typed "5"
                    |> changed "5"
                    |> apply [ Page.ThreadsMsg Threads.UndoKeyed ]
                    |> Expect.all
                        [ fieldShows { plain | value = "5", unsent = True }
                        , syncLine (Just "Sending 2 changes…")
                        ]
        , test "a number not yet sent is kept over a reload, shown marked, and sent with its change id" <|
            \_ ->
                reloadAfter [ fieldMsg "change" "12" ]
                    (apply [ loaded start, Page.TabOpened "backlog" ] TestPage.fresh)
                    |> Expect.all
                        [ \m -> Main.requestsFor m Page.Started |> Expect.equal [ slotsRequest "page-2" 1 12, Requests.boardRequest "page-2" 0 Nothing, Requests.backlogRequest "page-2" ]
                        , apply [ loaded start, Page.TabOpened "backlog" ] >> fieldShows { plain | value = "12", unsent = True }
                        ]
        , describe "text typed and not yet set stays in the field over a board reply"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            apply [ loaded start, Page.TabOpened "backlog" ] TestPage.fresh
                                |> typed row.text
                                |> apply [ row.reply ]
                                |> fieldShows { plain | value = row.text }
                )
                [ { name = "with the same number", text = "12", reply = boardChanged { start | seq = 2 } }
                , { name = "with another number", text = "12", reply = boardChanged { start | seq = 2, of_ = 5 } }
                , { name = "a whole one at the page's seq", text = "12", reply = loaded { start | of_ = 5 } }
                ]
            )
        , test "a number out of range stays in the field over a board reply with another, which the text then names" <|
            \_ ->
                apply [ loaded start, Page.TabOpened "backlog" ] TestPage.fresh
                    |> typed "17"
                    |> changed "17"
                    |> apply [ boardChanged { start | seq = 2, of_ = 5 } ]
                    |> fieldShows { plain | value = "17", refused = Just "Not applied: a whole number from 0 to 16. 5 holds." }
        , test "the text names the number the board says, not one still to be sent" <|
            \_ ->
                apply [ loaded start, Page.TabOpened "backlog" ] TestPage.fresh
                    |> typed "12"
                    |> changed "12"
                    |> typed "17"
                    |> changed "17"
                    |> fieldShows { plain | value = "17", unsent = True, refused = Just notFrom16 }
        , test "text typed and not yet set is not kept by the saved page" <|
            \_ ->
                apply [ loaded start, Page.TabOpened "backlog" ] TestPage.fresh
                    |> typed "12"
                    |> saved (fieldShows plain)
        , describe "a number docket refuses stays in the field with why"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            row.page ()
                                |> Expect.all
                                    [ fieldShows { plain | value = row.value, refused = Just row.refused }
                                    , syncLine Nothing
                                    , viewing >> Query.findAll [ dataPiece "notice" ] >> Query.count (Expect.equal 0)
                                    ]
                )
                [ { name = "at once", page = \_ -> refusedTwelve, value = "12", refused = notFrom8 }
                , { name = "through a change of the board, whose number the text then names", page = \_ -> apply [ boardChanged { start | seq = 2, of_ = 5 } ] refusedTwelve, value = "12", refused = "Not applied: a whole number from 0 to 8. 5 holds." }
                , { name = "while newer text is typed after it", page = \_ -> typed "7" refusedTwelve, value = "7", refused = notFrom8 }
                , { name = "when the change was stored before a reload and refused before the page has a board"
                  , page =
                        \_ ->
                            reloadAfter [ fieldMsg "change" "12" ] (apply [ loaded start, Page.TabOpened "backlog" ] TestPage.fresh)
                                |> apply [ refused 1, loaded start, Page.TabOpened "backlog" ]
                  , value = "12"
                  , refused = notFrom8
                  }
                ]
            )
        , describe "the text goes, or gives way to the next one, at the next change event in the field"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            row.page ()
                                |> typed row.text
                                |> changed row.text
                                |> fieldShows row.want
                )
                [ { name = "docket's, with a number that is sent", page = \_ -> refusedTwelve, text = "5", want = { plain | value = "5", unsent = True } }
                , { name = "docket's, with a number out of range", page = \_ -> refusedTwelve, text = "17", want = { plain | value = "17", refused = Just notFrom16 } }
                , { name = "the page's own, with a number that is sent", page = \_ -> apply [ loaded start, Page.TabOpened "backlog" ] TestPage.fresh |> typed "17" |> changed "17", text = "4", want = { plain | value = "4", unsent = True } }
                ]
            )
        , describe "a refusal that comes late is not shown"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            apply [ loaded start, Page.TabOpened "backlog" ] TestPage.fresh
                                |> typed "12"
                                |> changed "12"
                                |> row.meanwhile
                                |> apply [ refused 1 ]
                                |> fieldShows row.want
                )
                [ { name = "after a later number was set", meanwhile = typed "5" >> changed "5", want = { plain | value = "5", unsent = True } }
                , { name = "after a later change event that sent nothing", meanwhile = typed "17" >> changed "17", want = { plain | value = "17", refused = Just notFrom16 } }
                , { name = "while newer text is typed", meanwhile = typed "7", want = { plain | value = "7" } }
                ]
            )
        , describe "after a reload docket's refusal is there unless a change event followed, and a number not sent never is"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            storageAfter row.before (apply [ loaded start, Page.TabOpened "backlog" ] TestPage.fresh) []
                                |> storageAfter row.otherTab (apply [ loaded start, Page.TabOpened "backlog" ] otherFresh)
                                |> reloaded
                                |> apply (row.after ++ [ loaded row.board, Page.TabOpened "backlog" ])
                                |> fieldShows row.want
                )
                [ { name = "a refused number is there with why"
                  , before = [ fieldMsg "change" "12", \_ -> Ok (refused 1) ]
                  , otherTab = []
                  , after = []
                  , board = start
                  , want = { plain | value = "12", refused = Just notFrom8 }
                  }
                , { name = "a refusal that came while newer text was only typed is there"
                  , before = [ fieldMsg "change" "12", fieldMsg "input" "7", \_ -> Ok (refused 1) ]
                  , otherTab = []
                  , after = []
                  , board = start
                  , want = { plain | value = "12", refused = Just notFrom8 }
                  }
                , { name = "a refusal followed by a number that was sent is gone"
                  , before = [ fieldMsg "change" "12", \_ -> Ok (refused 1), fieldMsg "change" "5" ]
                  , otherTab = []
                  , after = []
                  , board = start
                  , want = { plain | value = "5", unsent = True }
                  }
                , { name = "a refusal followed by a number out of range is gone, and so is that number"
                  , before = [ fieldMsg "change" "12", \_ -> Ok (refused 1), fieldMsg "change" "17" ]
                  , otherTab = []
                  , after = []
                  , board = start
                  , want = plain
                  }
                , { name = "a number out of range is gone"
                  , before = [ fieldMsg "change" "17" ]
                  , otherTab = []
                  , after = []
                  , board = start
                  , want = plain
                  }
                , { name = "a refusal of a number followed, before the reload, by a change event that sent nothing is not shown"
                  , before = [ fieldMsg "change" "12", fieldMsg "change" "17" ]
                  , otherTab = []
                  , after = [ refused 1 ]
                  , board = start
                  , want = plain
                  }
                , { name = "a refusal of a number followed, before the reload, by a later number is not shown"
                  , before = [ fieldMsg "change" "12", fieldMsg "change" "5" ]
                  , otherTab = []
                  , after = [ refused 1 ]
                  , board = start
                  , want = { plain | value = "5", unsent = True }
                  }
                , { name = "a refusal followed, in another tab that does not know of it, by a number docket took is gone"
                  , before = [ fieldMsg "change" "12", \_ -> Ok (refused 1) ]
                  , otherTab = [ fieldMsg "change" "5", \_ -> Ok (TestPage.replyLanded "page-b:1" 2) ]
                  , after = []
                  , board = { start | seq = 2, of_ = 5 }
                  , want = { plain | value = "5" }
                  }
                , { name = "a refusal followed, in another tab that does not know of it, by a number out of range is gone"
                  , before = [ fieldMsg "change" "12", \_ -> Ok (refused 1) ]
                  , otherTab = [ fieldMsg "change" "17" ]
                  , after = []
                  , board = start
                  , want = plain
                  }
                ]
            )
        , test "a stored number refused before the page has a board is there with why after a second reload" <|
            \_ ->
                let
                    stored : List Encode.Value
                    stored =
                        storageAfter [ fieldMsg "change" "12" ] (apply [ loaded start, Page.TabOpened "backlog" ] TestPage.fresh) []
                in
                storageAfter [ \_ -> Ok (refused 1) ] (reloaded stored) stored
                    |> reloaded
                    |> apply [ loaded start, Page.TabOpened "backlog" ]
                    |> fieldShows { plain | value = "12", refused = Just notFrom8 }
        ]


type alias Board =
    { seq : Int
    , on : Bool
    , of_ : Int
    , cores : Int
    , next : Bool
    }


{-| Scheduler off, 3 slots on 16 cores, nothing next.
-}
start : Board
start =
    { seq = 1, on = False, of_ = 3, cores = 16, next = False }


{-| The snapshot as docket spells it. With next, the scheduler is on.
-}
snapshot : Board -> Snapshot.Snapshot
snapshot board =
    let
        scheduler : List ( String, Encode.Value )
        scheduler =
            [ ( "on", Encode.bool (board.on || board.next) )
            , ( "slots", Encode.object [ ( "of", Encode.int board.of_ ), ( "cores", Encode.int board.cores ) ] )
            ]
                ++ (if board.next then
                        [ ( "next", Encode.object [ ( "id", Encode.string "al-g" ), ( "title", Encode.string "Icons" ) ] ) ]

                    else
                        []
                   )
    in
    Encode.object
        [ ( "seq", Encode.int board.seq )
        , ( "sessions", Encode.list identity [] )
        , ( "scheduler", Encode.object scheduler )
        ]
        |> Decode.decodeValue Snapshot.decoder
        |> Result.withDefault Fixtures.board


loaded : Board -> Page.Msg
loaded =
    snapshot >> TestPage.boardLoaded


boardChanged : Board -> Page.Msg
boardChanged =
    snapshot >> TestPage.boardChanged


{-| What the drawn field sends for the event with this text in it.
-}
fieldMsg : String -> String -> Page.Model -> Result String Page.Msg
fieldMsg event text model =
    viewing model
        |> Query.find [ dataPart "slots" ]
        |> Query.find [ Selector.tag "input" ]
        |> Event.simulate (Event.custom event (Encode.object [ ( "target", Encode.object [ ( "value", Encode.string text ) ] ) ]))
        |> Event.toResult


{-| The page after the field's event; as it was when the field takes none.
-}
fieldEvent : String -> String -> Page.Model -> Page.Model
fieldEvent event text model =
    fieldMsg event text model
        |> Result.map (\msg -> apply [ msg ] model)
        |> Result.withDefault model


typed : String -> Page.Model -> Page.Model
typed =
    fieldEvent "input"


changed : String -> Page.Model -> Page.Model
changed =
    fieldEvent "change"


{-| What the page asks for at the input event: nothing when the field takes none.
-}
requestsOnInput : String -> Page.Model -> List Requests.Request
requestsOnInput text model =
    fieldMsg "input" text model
        |> Result.map (Main.requestsFor model)
        |> Result.withDefault []


requestsOnChange : String -> Page.Model -> Result String (List Requests.Request)
requestsOnChange text model =
    fieldMsg "change" text model
        |> Result.map (Main.requestsFor model)


landed : Int -> Int -> Page.Msg
landed n seq =
    TestPage.replyLanded ("page-1:" ++ String.fromInt n) seq


{-| Docket's refusal, as after a restart on 8 cores.
-}
refused : Int -> Page.Msg
refused n =
    TestPage.replyRefused ("page-1:" ++ String.fromInt n) "a whole number from 0 to 8"


{-| The text beside the field for docket's refusal, with 3 holding.
-}
notFrom8 : String
notFrom8 =
    "Not applied: a whole number from 0 to 8. 3 holds."


{-| The text beside the field for the page's own, on 16 cores with 3 holding.
-}
notFrom16 : String
notFrom16 =
    "Not applied: a whole number from 0 to 16. 3 holds."


{-| 12 was set and docket refused it.
-}
refusedTwelve : Page.Model
refusedTwelve =
    apply [ loaded start, Page.TabOpened "backlog" ] TestPage.fresh
        |> typed "12"
        |> changed "12"
        |> apply [ refused 1 ]


slotsRequest : String -> Int -> Int -> Requests.Request
slotsRequest page n slots =
    { method = "POST"
    , url = "/api/scheduler/slots"
    , headers = [ ( "Docket-Page", page ), ( "Docket-Change", "page-1:" ++ String.fromInt n ) ]
    , body = Just (Encode.object [ ( "slots", Encode.int slots ) ])
    , timeout = Just 10000
    }


{-| A second tab on the same storage, with change ids of its own.
-}
otherFresh : Page.Model
otherFresh =
    Main.init { flags | page = "page-b" } |> Tuple.first


{-| The page reloaded after the messages, with what storage then holds.
-}
reloadAfter : List (Page.Model -> Result String Page.Msg) -> Page.Model -> Page.Model
reloadAfter steps model =
    storageAfter steps model [] |> reloaded


{-| What storage holds after the page's messages, from what it held before.
-}
storageAfter : List (Page.Model -> Result String Page.Msg) -> Page.Model -> List Encode.Value -> List Encode.Value
storageAfter steps model held =
    let
        step : (Page.Model -> Result String Page.Msg) -> ( Page.Model, List Encode.Value ) -> ( Page.Model, List Encode.Value )
        step msgFor ( before, stored ) =
            case msgFor before of
                Ok msg ->
                    let
                        after : Page.Model
                        after =
                            apply [ msg ] before
                    in
                    ( after, List.foldl TestPage.storageWrite stored (Main.unsentWritesFor before msg) )

                Err _ ->
                    ( before, stored )
    in
    List.foldl step ( model, held ) steps |> Tuple.second


{-| A page loaded with what storage holds.
-}
reloaded : List Encode.Value -> Page.Model
reloaded stored =
    Main.init { flags | page = "page-2", unsent = Just (Encode.encode 0 (Encode.list identity stored)) }
        |> Tuple.first


{-| What holds of the page read back from what it saves.
-}
saved : (Page.Model -> Expectation) -> Page.Model -> Expectation
saved want model =
    case Decode.decodeValue Page.modelDecoder (Page.encodeModel model) of
        Ok decoded ->
            want decoded

        Err error ->
            Expect.fail (Decode.errorToString error)


plain : { value : String, max : String, unsent : Bool, refused : Maybe String }
plain =
    { value = "3", max = "16", unsent = False, refused = Nothing }


{-| The field holds the text and the range's end, with the mark of a number not
yet sent and why one was not applied as wanted, and the page shows neither
elsewhere. With why, the field is marked invalid and the range gives way to it.
-}
fieldShows : { value : String, max : String, unsent : Bool, refused : Maybe String } -> Page.Model -> Expectation
fieldShows want =
    let
        invalid : Selector.Selector
        invalid =
            Selector.attribute (Html.Attributes.attribute "aria-invalid" "true")

        range : Selector.Selector
        range =
            Selector.exactText ("0 to " ++ want.max)

        marked : Query.Single msg -> Expectation
        marked =
            if want.refused == Nothing then
                Expect.all
                    [ Query.find [ Selector.tag "input" ] >> Query.hasNot [ invalid ]
                    , Query.has [ range ]
                    ]

            else
                Expect.all
                    [ Query.find [ Selector.tag "input" ] >> Query.has [ invalid ]
                    , Query.hasNot [ range ]
                    ]
    in
    viewing
        >> Expect.all
            [ Query.find [ dataPart "slots" ]
                >> Query.find [ Selector.tag "input" ]
                >> Query.has
                    [ Selector.attribute (Html.Attributes.value want.value)
                    , Selector.attribute (Html.Attributes.max want.max)
                    ]
            , partReads "unsent"
                (if want.unsent then
                    Just "Not sent yet"

                 else
                    Nothing
                )
            , partReads "refused" want.refused
            , Query.find [ dataPart "slots" ] >> marked
            ]


partReads : String -> Maybe String -> Query.Single msg -> Expectation
partReads name want =
    case want of
        Just line ->
            Expect.all
                [ Query.findAll [ dataPart name ] >> Query.count (Expect.equal 1)
                , Query.find [ dataPart "slots" ] >> Query.find [ dataPart name ] >> Query.has [ Selector.exactText line ]
                ]

        Nothing ->
            Query.findAll [ dataPart name ] >> Query.count (Expect.equal 0)


syncLine : Maybe String -> Page.Model -> Expectation
syncLine want model =
    case want of
        Just line ->
            viewing model
                |> Query.find [ dataPiece "sync" ]
                |> Query.has [ Selector.exactText line ]

        Nothing ->
            viewing model
                |> Query.findAll [ dataPiece "sync" ]
                |> Query.count (Expect.equal 0)
