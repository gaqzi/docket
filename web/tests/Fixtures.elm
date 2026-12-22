module Fixtures exposing (board, card, cardWithDetail, fresh, session)

import Board exposing (Status(..))
import Main
import RichText


fresh : Main.Model
fresh =
    Main.init { page = "page-1", report = Nothing, view = "board", unsent = Nothing } |> Tuple.first


card : Board.Card
card =
    { id = "c1"
    , source = "story-1"
    , briefing = "the server story; the docs carry on"
    , briefingDoc = RichText.fromText "the server story; the docs carry on"
    , question = "Which port?"
    , options = [ "8080", "9090" ]
    , recommendation = "Use 8080"
    , why = "It is free on every machine."
    , whyDoc = RichText.fromText "It is free on every machine."
    , details = []
    , status = Open
    , answer = ""
    }


cardWithDetail : Board.Card
cardWithDetail =
    { card | details = [ { title = "Today", body = "We use 4747.", bodyDoc = RichText.fromText "We use 4747.", option = Nothing } ] }


session : List Board.Card -> Board.Session
session cards =
    { session = "s1", project = "/work/p", cards = cards }


board : Board.Board
board =
    { undo = Nothing, seq = 1, prefixes = [], units = [], sessions = [ session [ cardWithDetail ] ] }
