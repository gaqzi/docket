module Kit.Seats exposing (Seat(..), Seen(..), forget, inSeats, orEmptyNodes, update)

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
update seen seats =
    let
        kept : List Seat
        kept =
            List.map (keep seen) seats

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
forget seats =
    List.filterMap forgetInside seats


{-| Nothing for an empty seat; a live one without the empty seats inside it.
-}
forgetInside : Seat -> Maybe Seat
forgetInside (Seat seat) =
    if seat.live then
        Just (Seat { seat | inside = forget seat.inside })

    else
        Nothing


keep : List Seen -> Seat -> Seat
keep seen (Seat seat) =
    if not seat.live then
        Seat seat

    else
        case List.head (List.filter (\(Seen name _) -> name == seat.name) seen) of
            Just (Seen _ inside) ->
                Seat { seat | inside = update inside seat.inside }

            Nothing ->
                Seat { seat | live = False, inside = [] }


add : Seen -> List Seat -> List Seat
add (Seen name inside) seats =
    seats ++ [ Seat { key = unused (List.map (\(Seat seat) -> seat.key) seats) name, name = name, live = True, inside = update inside [] } ]


unused : List String -> String -> String
unused taken key =
    if List.member key taken then
        unused taken (key ++ "'")

    else
        key


liveName : Seat -> Maybe String
liveName (Seat seat) =
    if seat.live then
        Just seat.name

    else
        Nothing


{-| Each seat under its key, with what is drawn for its name inside its own
seats; Nothing for an empty seat.
-}
inSeats : List Seat -> List ( String, List Seat -> a ) -> List ( String, Maybe a )
inSeats seats drawn =
    let
        drawnAt : { key : String, name : String, live : Bool, inside : List Seat } -> Maybe a
        drawnAt seat =
            if seat.live then
                drawn
                    |> List.filter (\( name, _ ) -> name == seat.name)
                    |> List.head
                    |> Maybe.map (\( _, draw ) -> draw seat.inside)

            else
                Nothing
    in
    List.map (\(Seat seat) -> ( seat.key, drawnAt seat )) seats


orEmptyNodes : List ( String, Maybe (Html msg) ) -> List ( String, Html msg )
orEmptyNodes =
    List.map (Tuple.mapSecond (Maybe.withDefault (text "")))
