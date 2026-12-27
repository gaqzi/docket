module Slots exposing (Seen(..), Slot(..), forget, inSlots, orEmptyNodes, update)

{-| The slots the page has drawn things in, in drawing order: lanes, their
stacks, their source groups and their cards. The slot of a thing that left
stays, empty, so that nothing after it moves in the page: Elm's keyed diff
moves, and so blurs, what follows two neighbours that go at once.

The live slots of a list must be in the order `Layout` gives the things in it:
the page draws from the slots and the keyboard goes by the layout, so where the
two part, the keyboard goes to the cards in another order than the page shows.
A new name goes last here and in `Layout`, so `Layout` must not give a new group
a key that it had in use, as its slot would be taken over where it stands.

-}

import Html exposing (Html, text)


{-| A thing the page shows now, by its name, with what it shows inside it.
-}
type Seen
    = Seen String (List Seen)


{-| A slot under its key in the page's list. It is live while what it was
named for is shown there.
-}
type Slot
    = Slot { key : String, name : String, live : Bool, inside : List Slot }


{-| The slots brought up to what is seen: a name no longer seen leaves its
slot empty, and a name with no live slot, new or returning, gets one at the
end under a key no other slot of the list has.
-}
update : List Seen -> List Slot -> List Slot
update seen slots =
    let
        kept : List Slot
        kept =
            List.map (keep seen) slots

        held : List String
        held =
            List.filterMap liveName kept
    in
    seen
        |> List.filter (\(Seen name _) -> not (List.member name held))
        |> List.foldl add kept


{-| The slots without the empty ones, at every depth.
-}
forget : List Slot -> List Slot
forget slots =
    List.filterMap forgetInside slots


{-| Nothing for an empty slot; a live one without the empty slots inside it.
-}
forgetInside : Slot -> Maybe Slot
forgetInside (Slot slot) =
    if slot.live then
        Just (Slot { slot | inside = forget slot.inside })

    else
        Nothing


keep : List Seen -> Slot -> Slot
keep seen (Slot slot) =
    if not slot.live then
        Slot slot

    else
        case List.head (List.filter (\(Seen name _) -> name == slot.name) seen) of
            Just (Seen _ inside) ->
                Slot { slot | inside = update inside slot.inside }

            Nothing ->
                Slot { slot | live = False, inside = [] }


add : Seen -> List Slot -> List Slot
add (Seen name inside) slots =
    slots ++ [ Slot { key = unused (List.map (\(Slot slot) -> slot.key) slots) name, name = name, live = True, inside = update inside [] } ]


unused : List String -> String -> String
unused taken key =
    if List.member key taken then
        unused taken (key ++ "'")

    else
        key


liveName : Slot -> Maybe String
liveName (Slot slot) =
    if slot.live then
        Just slot.name

    else
        Nothing


{-| Each slot under its key, with what is drawn for its name inside its own
slots; Nothing for an empty slot.
-}
inSlots : List Slot -> List ( String, List Slot -> a ) -> List ( String, Maybe a )
inSlots slots drawn =
    let
        drawnAt : { key : String, name : String, live : Bool, inside : List Slot } -> Maybe a
        drawnAt slot =
            if slot.live then
                drawn
                    |> List.filter (\( name, _ ) -> name == slot.name)
                    |> List.head
                    |> Maybe.map (\( _, draw ) -> draw slot.inside)

            else
                Nothing
    in
    List.map (\(Slot slot) -> ( slot.key, drawnAt slot )) slots


orEmptyNodes : List ( String, Maybe (Html msg) ) -> List ( String, Html msg )
orEmptyNodes =
    List.map (Tuple.mapSecond (Maybe.withDefault (text "")))
