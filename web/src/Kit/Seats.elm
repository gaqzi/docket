module Kit.Seats exposing (Seat(..), Seen(..), forget, inSlots, orEmptyNodes, update)

{-| The seats the page has drawn things in, in drawing order: projects, their
stacks, their source groups and their cards. The seat of a thing that left
stays, empty, so that nothing after it moves in the page: Elm's keyed diff
moves, and so blurs, what follows two neighbours that go at once.

The live seats of a list must be in the order `PageOrder` gives the things in
it: the page draws from the seats and the keyboard goes by the layout, so where
the two differ, the keyboard goes to the cards in another order than the page
shows. A new name goes last here and in `PageOrder`, so `PageOrder` must not
give a new group a key that it had in use, as its seat would be taken over
where it stands.

-}

import Html exposing (Html, text)


{-| A thing the page shows now, by its name, with what it shows inside it.
-}
type Seen
    = Seen String (List Seen)


{-| A seat under its key in the page's list. It is live while what it was
named for is shown there.
-}
type Seat
    = Seat { key : String, name : String, live : Bool, inside : List Seat }


{-| The seats brought up to what is seen: a name no longer seen leaves its
seat empty, and a name with no live seat, new or returning, gets one at the
end under a key no other seat of the list has.
-}
update : List Seen -> List Seat -> List Seat
update seen slots =
    let
        kept : List Seat
        kept =
            List.map (keep seen) slots

        held : List String
        held =
            List.filterMap liveName kept
    in
    seen
        |> List.filter (\(Seen name _) -> not (List.member name held))
        |> List.foldl add kept


{-| The seats without the empty ones, at every depth.
-}
forget : List Seat -> List Seat
forget slots =
    List.filterMap forgetInside slots


{-| Nothing for an empty seat; a live one without the empty seats inside it.
-}
forgetInside : Seat -> Maybe Seat
forgetInside (Seat slot) =
    if slot.live then
        Just (Seat { slot | inside = forget slot.inside })

    else
        Nothing


keep : List Seen -> Seat -> Seat
keep seen (Seat slot) =
    if not slot.live then
        Seat slot

    else
        case List.head (List.filter (\(Seen name _) -> name == slot.name) seen) of
            Just (Seen _ inside) ->
                Seat { slot | inside = update inside slot.inside }

            Nothing ->
                Seat { slot | live = False, inside = [] }


add : Seen -> List Seat -> List Seat
add (Seen name inside) slots =
    slots ++ [ Seat { key = unused (List.map (\(Seat slot) -> slot.key) slots) name, name = name, live = True, inside = update inside [] } ]


unused : List String -> String -> String
unused taken key =
    if List.member key taken then
        unused taken (key ++ "'")

    else
        key


liveName : Seat -> Maybe String
liveName (Seat slot) =
    if slot.live then
        Just slot.name

    else
        Nothing


{-| Each seat under its key, with what is drawn for its name inside its own
seats; Nothing for an empty seat.
-}
inSlots : List Seat -> List ( String, List Seat -> a ) -> List ( String, Maybe a )
inSlots slots drawn =
    let
        drawnAt : { key : String, name : String, live : Bool, inside : List Seat } -> Maybe a
        drawnAt slot =
            if slot.live then
                drawn
                    |> List.filter (\( name, _ ) -> name == slot.name)
                    |> List.head
                    |> Maybe.map (\( _, draw ) -> draw slot.inside)

            else
                Nothing
    in
    List.map (\(Seat slot) -> ( slot.key, drawnAt slot )) slots


orEmptyNodes : List ( String, Maybe (Html msg) ) -> List ( String, Html msg )
orEmptyNodes =
    List.map (Tuple.mapSecond (Maybe.withDefault (text "")))
