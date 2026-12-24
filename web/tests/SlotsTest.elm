module SlotsTest exposing (suite)

import Expect
import Slots exposing (Seen(..), Slot(..))
import Test exposing (Test, describe, test)


suite : Test
suite =
    describe "Slots"
        [ describe "update" (List.map updateRow updateRows)
        , test "forget drops every empty slot at every depth and keeps the order and keys of the rest" <|
            \_ ->
                [ gone "a"
                , live "b" [ live "c" [ gone "d", live "e" [] ], gone "f", live "g" [] ]
                , live "h" [] |> keyed "h'"
                , gone "i"
                ]
                    |> Slots.forget
                    |> Expect.equal
                        [ live "b" [ live "c" [ live "e" [] ], live "g" [] ]
                        , live "h" [] |> keyed "h'"
                        ]
        ]


type alias UpdateRow =
    { name : String
    , before : List Slot
    , seen : List Seen
    , want : List Slot
    }


updateRow : UpdateRow -> Test
updateRow row =
    test row.name <|
        \_ ->
            Slots.update row.seen row.before
                |> Expect.equal row.want


updateRows : List UpdateRow
updateRows =
    [ { name = "the same names seen leave every slot as it is"
      , before = [ live "a" [ live "b" [] ], live "c" [] ]
      , seen = [ Seen "a" [ Seen "b" [] ], Seen "c" [] ]
      , want = [ live "a" [ live "b" [] ], live "c" [] ]
      }
    , { name = "names seen for the first time get live slots keyed by name, in the order seen"
      , before = []
      , seen = [ Seen "a" [ Seen "b" [], Seen "c" [] ], Seen "d" [] ]
      , want = [ live "a" [ live "b" [], live "c" [] ], live "d" [] ]
      }
    , { name = "a name no longer seen stays where it was, empty and with nothing inside"
      , before = [ live "a" [ live "b" [] ], live "c" [] ]
      , seen = [ Seen "c" [] ]
      , want = [ gone "a", live "c" [] ]
      }
    , { name = "a name no longer seen inside a live slot stays empty there"
      , before = [ live "a" [ live "b" [], live "c" [] ] ]
      , seen = [ Seen "a" [ Seen "c" [] ] ]
      , want = [ live "a" [ gone "b", live "c" [] ] ]
      }
    , { name = "a new name goes to the end of its list, after an empty slot and whatever order it is seen in"
      , before = [ live "a" [ gone "b", live "c" [] ] ]
      , seen = [ Seen "a" [ Seen "d" [], Seen "c" [] ] ]
      , want = [ live "a" [ gone "b", live "c" [], live "d" [] ] ]
      }
    , { name = "a name that returns gets a new slot at the end with a primed key"
      , before = [ gone "a", live "b" [] ]
      , seen = [ Seen "a" [], Seen "b" [] ]
      , want = [ gone "a", live "b" [], live "a" [] |> keyed "a'" ]
      }
    , { name = "a name that returns a second time is primed until its key is unused"
      , before = [ gone "a", gone "a" |> keyed "a'" ]
      , seen = [ Seen "a" [] ]
      , want = [ gone "a", gone "a" |> keyed "a'", live "a" [] |> keyed "a''" ]
      }
    , { name = "a new name that another slot holds as its key is primed"
      , before = [ gone "a", live "a" [] |> keyed "a'" ]
      , seen = [ Seen "a" [], Seen "a'" [] ]
      , want = [ gone "a", live "a" [] |> keyed "a'", live "a'" [] |> keyed "a''" ]
      }
    , { name = "a returned name keeps its primed key and the empty slot of the same name stays"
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


{-| A live slot keyed by its name, with these inside it.
-}
live : String -> List Slot -> Slot
live name inside =
    Slot { key = name, name = name, live = True, inside = inside }


{-| The empty slot left by a name, keyed by that name.
-}
gone : String -> Slot
gone name =
    Slot { key = name, name = name, live = False, inside = [] }


keyed : String -> Slot -> Slot
keyed key (Slot slot) =
    Slot { slot | key = key }
