module GlideTest exposing (suite)

import Board exposing (Status(..))
import Expect
import Fixtures
import Json.Decode as Decode
import Main exposing (Motion(..))
import Sync
import Test exposing (Test, describe, test)


suite : Test
suite =
    describe "the scroll to a card"
        [ describe "docket glides when it moves the owner, and jumps when the owner moves"
            (List.map scrollRow
                [ { name = "a clicked option glides to the next card"
                  , before = focusedOnC1
                  , msg = Main.AnswerPressed "c1" "8080"
                  , want = Just ( "c2", Glide )
                  }
                , { name = "an option picked by key glides to the next card"
                  , before = focusedOnC1
                  , msg = Main.OptionKeyed "c1" "8080"
                  , want = Just ( "c2", Glide )
                  }
                , { name = "a clicked park glides to the next card"
                  , before = focusedOnC1
                  , msg = Main.LaterPressed "c1"
                  , want = Just ( "c2", Glide )
                  }
                , { name = "a park by key glides to the next card"
                  , before = focusedOnC1
                  , msg = Main.ParkKeyed "c1"
                  , want = Just ( "c2", Glide )
                  }
                , { name = "a clicked Use glides to the next card"
                  , before = typedOnC1 "Yes, later"
                  , msg = Main.TypedUsed "c1"
                  , want = Just ( "c2", Glide )
                  }
                , { name = "Enter in the field glides to the next card"
                  , before = typedOnC1 "Yes, later"
                  , msg = Main.TypedKeyed "c1"
                  , want = Just ( "c2", Glide )
                  }
                , { name = "an undo glides back to the card it reopens"
                  , before = answeredC1
                  , msg = Main.UndoKeyed
                  , want = Just ( "c1", Glide )
                  }
                , { name = "a move by key jumps to its card"
                  , before = focusedOnC1
                  , msg = Main.CardMoved "c2"
                  , want = Just ( "c2", Jump )
                  }
                , { name = "a section opened by a click jumps to its card"
                  , before = detailOnC1
                  , msg = Main.DetailToggled "c1" "Today" True
                  , want = Just ( "c1", Jump )
                  }
                , { name = "a section closed by a click scrolls nowhere"
                  , before = openedOnC1
                  , msg = Main.DetailToggled "c1" "Today" False
                  , want = Nothing
                  }
                , { name = "a section drawn open, which the model already held open, scrolls nowhere"
                  , before = openedOnC1
                  , msg = Main.DetailToggled "c1" "Today" True
                  , want = Nothing
                  }
                , { name = "details opened by key jump to their card"
                  , before = detailOnC1
                  , msg = Main.DetailsKeyed "c1"
                  , want = Just ( "c1", Jump )
                  }
                , { name = "details closed by key scroll nowhere"
                  , before = openedOnC1
                  , msg = Main.DetailsKeyed "c1"
                  , want = Nothing
                  }
                , { name = "an option's details opened by key jump to their card"
                  , before = detailOnC1
                  , msg = Main.OptionDetailsKeyed "c1" "9090"
                  , want = Just ( "c1", Jump )
                  }
                , { name = "an option's details closed by key scroll nowhere"
                  , before = applied [ Main.OptionDetailsKeyed "c1" "9090" ] detailOnC1
                  , msg = Main.OptionDetailsKeyed "c1" "9090"
                  , want = Nothing
                  }
                , { name = "the loaded board an answer's scroll waited for glides to the focused card"
                  , before = answeredC1
                  , msg = Main.BoardLoaded Nothing (Ok boardAfterAnswer)
                  , want = Just ( "c2", Glide )
                  }
                , { name = "the changed board an answer's scroll waited for glides to the focused card"
                  , before = answeredC1
                  , msg = Main.BoardChanged Nothing boardAfterAnswer
                  , want = Just ( "c2", Glide )
                  }
                , { name = "the board an answer's scroll waited for glides to the card the owner has since moved to"
                  , before = applied [ Main.CardMoved "c3" ] answeredC1
                  , msg = Main.BoardChanged Nothing boardAfterAnswer
                  , want = Just ( "c3", Glide )
                  }
                , { name = "an answer on a card a pending Send has locked scrolls nowhere"
                  , before = lockedC1
                  , msg = Main.AnswerPressed "c1" "9090"
                  , want = Nothing
                  }
                , { name = "a blank typed answer scrolls nowhere"
                  , before = typedOnC1 "   "
                  , msg = Main.TypedKeyed "c1"
                  , want = Nothing
                  }
                , { name = "an undo with nothing to undo scrolls nowhere"
                  , before = focusedOnC1
                  , msg = Main.UndoKeyed
                  , want = Nothing
                  }
                , { name = "a board with no scroll pending scrolls nowhere"
                  , before = focusedOnC1
                  , msg = Main.BoardChanged Nothing boardAfterAnswer
                  , want = Nothing
                  }
                , { name = "a card that only takes focus scrolls nowhere"
                  , before = focusedOnC1
                  , msg = Main.CardFocused "c2"
                  , want = Nothing
                  }
                , { name = "a file opened at a line scrolls to no card"
                  , before = focusedOnC1
                  , msg = Main.FileOpened "s1" "web/cart.go" (Just 3)
                  , want = Nothing
                  }
                , { name = "a loaded report whose history holds an answer scrolls to no card"
                  , before = focusedOnC1
                  , msg = Main.ReportLoaded (Ok { messages = [ Main.OptionKeyed "c1" "8080" ], scroll = { x = 0, y = 300 }, model = Nothing })
                  , want = Nothing
                  }
                , { name = "a restored report that holds a section open scrolls to no card"
                  , before = detailOnC1
                  , msg = Main.ReportLoaded (Ok { messages = [], scroll = { x = 0, y = 300 }, model = Just openedOnC1 })
                  , want = Nothing
                  }
                , { name = "a clicked Send that moves on glides to the next stack's card"
                  , before = onFinishedStack
                  , msg = Main.SendPressed "s1"
                  , want = Just ( "c2", Glide )
                  }
                , { name = "a Send by key that moves on glides to the next stack's card"
                  , before = onFinishedStack
                  , msg = Main.SendKeyed "s1"
                  , want = Just ( "c2", Glide )
                  }
                , { name = "a clicked Send that leaves the active card scrolls nowhere"
                  , before = onOtherStack
                  , msg = Main.SendPressed "s1"
                  , want = Nothing
                  }
                , { name = "a Send by key that leaves the active card scrolls nowhere"
                  , before = onOpenCardOfStackToSend
                  , msg = Main.SendKeyed "s1"
                  , want = Nothing
                  }
                , { name = "the board shown after a Send that moved on glides to the new card"
                  , before = applied [ Main.SendKeyed "s1" ] onFinishedStack
                  , msg = Main.BoardChanged Nothing boardAfterSend
                  , want = Just ( "c2", Glide )
                  }
                , { name = "the board shown after a Send that left the active card scrolls nowhere"
                  , before = applied [ Main.SendPressed "s1" ] onOtherStack
                  , msg = Main.BoardChanged Nothing boardAfterSend
                  , want = Nothing
                  }
                , { name = "a board that still holds the sent card after a Send that moved on scrolls nowhere"
                  , before = applied [ Main.SendKeyed "s1" ] onFinishedStack
                  , msg = Main.BoardChanged Nothing boardBeforeSend
                  , want = Nothing
                  }
                , { name = "the board without the sent card glides to the new card, also after one that still held it"
                  , before = applied [ Main.SendKeyed "s1", Main.BoardChanged Nothing boardBeforeSend ] onFinishedStack
                  , msg = Main.BoardChanged Nothing boardAfterSend
                  , want = Just ( "c2", Glide )
                  }
                , { name = "a model saved and read back after a Send still glides on the board without the sent card"
                  , before = applied [ Main.BoardChanged Nothing boardBeforeSend ] (savedAndRead (applied [ Main.SendKeyed "s1" ] onFinishedStack))
                  , msg = Main.BoardChanged Nothing boardAfterSend
                  , want = Just ( "c2", Glide )
                  }
                , { name = "the next board after a refused Send glides to the new card, though it still holds the card"
                  , before = applied [ Main.SendKeyed "s1", refusedSend ] onFinishedStack
                  , msg = Main.BoardChanged Nothing boardBeforeSend
                  , want = Just ( "c2", Glide )
                  }
                , { name = "a refused Send does not hold back the scroll of a later answer"
                  , before = applied [ Main.SendKeyed "s1", refusedSend, Main.OptionKeyed "c2" "8080" ] onFinishedStack
                  , msg = Main.BoardChanged Nothing boardBeforeSend
                  , want = Just ( "c4", Glide )
                  }
                , { name = "a Send that leaves the active card does not hold back a pending answer's scroll"
                  , before = applied [ Main.OptionKeyed "c2" "8080", Main.SendKeyed "s1" ] (onStacks [ answered "c1" ] "c2")
                  , msg = Main.BoardChanged Nothing boardBeforeSend
                  , want = Just ( "c4", Glide )
                  }
                ]
            )
        , test "the measured glide changes nothing in the model and is not kept in the history" <|
            \_ ->
                let
                    after : Main.Model
                    after =
                        applied [ Main.GlideMeasured "c2" (Just 412) ] answeredC1
                in
                ( Main.encodeModel after, Main.messages after )
                    |> Expect.equal ( Main.encodeModel answeredC1, Main.messages answeredC1 )
        , test "a glide measured for the focused card is sent to the browser" <|
            \_ ->
                Main.update (Main.GlideMeasured "c2" (Just 412)) answeredC1
                    |> Tuple.second
                    |> Expect.notEqual Cmd.none
        , test "a glide measured for a card focus has since left is not sent" <|
            \_ ->
                Main.update (Main.GlideMeasured "c2" (Just 412)) (applied [ Main.CardMoved "c1" ] answeredC1)
                    |> Tuple.second
                    |> Expect.equal Cmd.none
        ]


type alias ScrollRow =
    { name : String
    , before : Main.Model
    , msg : Main.Msg
    , want : Maybe ( String, Motion )
    }


scrollRow : ScrollRow -> Test
scrollRow { name, before, msg, want } =
    test name <|
        \_ ->
            Main.cardToScroll msg before (applied [ msg ] before)
                |> Expect.equal want


applied : List Main.Msg -> Main.Model -> Main.Model
applied msgs model =
    List.foldl (\msg m -> Main.update msg m |> Tuple.first) model msgs


boardOf : Int -> List Board.Card -> Board.Board
boardOf seq cards =
    let
        base : Board.Board
        base =
            Fixtures.board
    in
    { base | seq = seq, sessions = [ Fixtures.session cards ] }


card : String -> Board.Card
card id =
    let
        base : Board.Card
        base =
            Fixtures.card
    in
    { base | id = id }


answered : String -> Board.Card
answered id =
    let
        base : Board.Card
        base =
            card id
    in
    { base | status = Answered, answer = "8080" }


shown : List Board.Card -> Main.Model
shown cards =
    applied [ Main.BoardLoaded Nothing (Ok (boardOf 1 cards)), Main.CardFocused "c1" ] Fixtures.fresh


focusedOnC1 : Main.Model
focusedOnC1 =
    shown [ card "c1", card "c2", card "c3" ]


typedOnC1 : String -> Main.Model
typedOnC1 text =
    applied [ Main.FieldFocused "c1", Main.TypedChanged "c1" text ] focusedOnC1


detailOnC1 : Main.Model
detailOnC1 =
    let
        base : Board.Card
        base =
            Fixtures.cardWithDetail
    in
    shown [ { base | id = "c1" } ]


openedOnC1 : Main.Model
openedOnC1 =
    applied [ Main.DetailToggled "c1" "Today" True ] detailOnC1


{-| c1 has just been picked: focus is on c2 and a scroll waits for the board.
-}
answeredC1 : Main.Model
answeredC1 =
    applied [ Main.OptionKeyed "c1" "8080" ] focusedOnC1


boardAfterAnswer : Board.Board
boardAfterAnswer =
    boardOf 2 [ answered "c1", card "c2", card "c3" ]


{-| s1's stack of c1, answered or sent, and in the first one the open c3,
above s2's open c2 and c4.
-}
twoStacks : Int -> List Board.Card -> Board.Board
twoStacks seq first =
    let
        base : Board.Board
        base =
            Fixtures.board

        second : Board.Session
        second =
            Fixtures.session [ card "c2", card "c4" ]
    in
    { base | seq = seq, sessions = [ Fixtures.session first, { second | session = "s2" } ] }


onStacks : List Board.Card -> String -> Main.Model
onStacks first focus =
    applied [ Main.BoardLoaded Nothing (Ok (twoStacks 1 first)), Main.CardFocused focus ] Fixtures.fresh


onFinishedStack : Main.Model
onFinishedStack =
    onStacks [ answered "c1" ] "c1"


onOtherStack : Main.Model
onOtherStack =
    onStacks [ answered "c1" ] "c4"


onOpenCardOfStackToSend : Main.Model
onOpenCardOfStackToSend =
    onStacks [ answered "c1", card "c3" ] "c3"


{-| A board that does not show the send of s1 yet.
-}
boardBeforeSend : Board.Board
boardBeforeSend =
    twoStacks 2 [ answered "c1" ]


boardAfterSend : Board.Board
boardAfterSend =
    let
        base : Board.Card
        base =
            answered "c1"
    in
    twoStacks 3 [ { base | status = Sent } ]


{-| Docket's refusal of the first change the page queues.
-}
refusedSend : Main.Msg
refusedSend =
    Main.ChangeReplied "page-1:1" (Sync.Refused "nothing to send")


savedAndRead : Main.Model -> Main.Model
savedAndRead model =
    Decode.decodeValue Main.modelDecoder (Main.encodeModel model)
        |> Result.withDefault Fixtures.fresh


lockedC1 : Main.Model
lockedC1 =
    applied [ Main.SendPressed "s1" ] (shown [ answered "c1", card "c2" ])
