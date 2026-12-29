module Kit.SeatsTest exposing (suite)

import Expect
import Kit.Seats as Seats exposing (Seat(..), Seen(..))
import Test exposing (Test, describe, test)


suite : Test
suite =
    describe "Seats"
        [ describe "update" (List.map updateRow updateRows)
        , test "forget drops every empty seat at every depth and keeps the order and keys of the rest" <|
            \_ ->
                [ gone "a"
                , live "b" [ live "c" [ gone "d", live "e" [] ], gone "f", live "g" [] ]
                , live "h" [] |> keyed "h'"
                , gone "i"
                ]
                    |> Seats.forget
                    |> Expect.equal
                        [ live "b" [ live "c" [ live "e" [] ], live "g" [] ]
                        , live "h" [] |> keyed "h'"
                        ]
        ]


type alias UpdateRow =
    { name : String
    , before : List Seat
    , seen : List Seen
    , want : List Seat
    }


updateRow : UpdateRow -> Test
updateRow row =
    test row.name <|
        \_ ->
            Seats.update row.seen row.before
                |> Expect.equal row.want


updateRows : List UpdateRow
updateRows =
    [ { name = "the same names seen leave every seat as it is"
      , before = [ live "a" [ live "b" [] ], live "c" [] ]
      , seen = [ Seen "a" [ Seen "b" [] ], Seen "c" [] ]
      , want = [ live "a" [ live "b" [] ], live "c" [] ]
      }
    , { name = "names seen for the first time get live seats keyed by name, in the order seen"
      , before = []
      , seen = [ Seen "a" [ Seen "b" [], Seen "c" [] ], Seen "d" [] ]
      , want = [ live "a" [ live "b" [], live "c" [] ], live "d" [] ]
      }
    , { name = "a name no longer seen stays where it was, empty and with nothing inside"
      , before = [ live "a" [ live "b" [] ], live "c" [] ]
      , seen = [ Seen "c" [] ]
      , want = [ gone "a", live "c" [] ]
      }
    , { name = "a name no longer seen inside a live seat stays empty there"
      , before = [ live "a" [ live "b" [], live "c" [] ] ]
      , seen = [ Seen "a" [ Seen "c" [] ] ]
      , want = [ live "a" [ gone "b", live "c" [] ] ]
      }
    , { name = "a new name goes to the end of its list, after an empty seat and whatever order it is seen in"
      , before = [ live "a" [ gone "b", live "c" [] ] ]
      , seen = [ Seen "a" [ Seen "d" [], Seen "c" [] ] ]
      , want = [ live "a" [ gone "b", live "c" [], live "d" [] ] ]
      }
    , { name = "a name that returns gets a new seat at the end with a primed key"
      , before = [ gone "a", live "b" [] ]
      , seen = [ Seen "a" [], Seen "b" [] ]
      , want = [ gone "a", live "b" [], live "a" [] |> keyed "a'" ]
      }
    , { name = "a name that returns a second time is primed until its key is unused"
      , before = [ gone "a", gone "a" |> keyed "a'" ]
      , seen = [ Seen "a" [] ]
      , want = [ gone "a", gone "a" |> keyed "a'", live "a" [] |> keyed "a''" ]
      }
    , { name = "a new name that another seat holds as its key is primed"
      , before = [ gone "a", live "a" [] |> keyed "a'" ]
      , seen = [ Seen "a" [], Seen "a'" [] ]
      , want = [ gone "a", live "a" [] |> keyed "a'", live "a'" [] |> keyed "a''" ]
      }
    , { name = "a returned name keeps its primed key and the empty seat of the same name stays"
      , before = [ gone "a", live "a" [ live "b" [] ] |> keyed "a'" ]
      , seen = [ Seen "a" [ Seen "b" [] ] ]
      , want = [ gone "a", live "a" [ live "b" [] ] |> keyed "a'" ]
      }
    , { name = "a name that moved to another list is empty where it was and keyed by its name where it is"
      , before = [ live "a" [ live "c" [] ], live "b" [] ]
      , seen = [ Seen "a" [], Seen "b" [ Seen "c" [] ] ]
      , want = [ live "a" [ gone "c" ], live "b" [ live "c" [] ] ]
      }
    ]


{-| A live seat keyed by its name, with these inside it.
-}
live : String -> List Seat -> Seat
live name inside =
    Seat { key = name, name = name, live = True, inside = inside }


{-| The empty seat left by a name, keyed by that name.
-}
gone : String -> Seat
gone name =
    Seat { key = name, name = name, live = False, inside = [] }


keyed : String -> Seat -> Seat
keyed key (Seat seat) =
    Seat { seat | key = key }
