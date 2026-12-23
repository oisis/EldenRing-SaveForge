# 38 — Zabijanie i wskrzeszanie bossów

> **Typ**: Opis działania
> **Status**: ✅ Zaimplementowane
> **Kod**: `backend/db/data/bosses.go`, `backend/db/bosses.go`, `internal/application/app_world.go`, `frontend/src/components/WorldTab.tsx`

---

## Co zapisuje zabicie

O tym, czy boss stoi na arenie, decyduje jedna flaga zabicia. Flaga 9xxx, którą
SaveForge do wersji 1.9.0 zapisywał samą, jest tylko kopią, więc boss dalej żył.
Każdy wpis w `data.Bosses` ma teraz pięć grup flag:

| Grupa | Zawartość | Zabicie | Wskrzeszenie |
|-------|-----------|---------|--------------|
| `State` | flaga zabicia, 9xxx, 1xxx | ustawia | czyści |
| `Extra` | zapis 61xxx, 93xx, odebrana nagroda, odblokowania, flagi fabuły i postaci | ustawia | zostawia |
| `Clear` | flagi, które gra wyłącza przy zabiciu | czyści | zostawia |
| `Quest` | kroki zadań postaci, z `From` do `To` | warunkowo | zostawia |
| `Revive` | flagi zadań mówiące, że boss nie żyje jako postać | ustawiają grupy wyżej | czyści |

100 z 211 walk nie ma flagi 9xxx. Ich ID to flaga zabicia. Pozostałe 111 używa
flagi 9xxx jako ID, bo zapisane presety ją przechowują.

### Kroki zadań

Stany zadania jednej postaci wykluczają się. Kenneth Haight jest na przykład
w jednym ze stanów 3905, 3907 lub 3909. Zabicie przesuwa postać tylko z tego stanu,
z którego przesuwała ją gra. Zadanie, które zaszło dalej, zostaje bez zmian.

### Posiadacze Wielkich Run

Flagi od 171 do 177 oznaczają śmierć siedmiu posiadaczy Wielkich Run. Flagi od 181
do 187 mówią, ilu z nich nie żyje: 180+n jest włączona, gdy zginęło co najmniej n.
Liczba jest wyliczana po każdym zabiciu.

### Nagrody

Gra oznacza nagrodę jako odebraną (flagi 5xxxxx i 400xxx) w chwili śmierci bossa
i SaveForge robi to samo. Przedmiot nie trafia do ekwipunku. Zakładka o tym
informuje.

## Przypadki szczególne

- Śmierć Morgotta oznacza też śmierć Margita. Wskrzeszenie Morgotta nie przywraca
  Margita.
- Śmierć Maliketha ustawia też 118 (scena po walce została odtworzona). Bez niej
  gra uruchamiała tę scenę około minuty po wczytaniu i się zamykała.
- Śmierć Maliketha zamienia Leyndell w Stolicę Popiołów. Aplikacja najpierw pyta,
  a wskrzeszenie tego nie cofa.
- Po śmierci Radahna gra odtwarza przerywnik ze spadającą gwiazdą, który ustawia
  kolejne flagi (310, 910, 9410, 9413, od 9415 do 9417, 1252380710, 1252380720,
  1052389200). Zabicie zapisuje także je. Bez nich gra przy każdym wczytaniu
  przenosiła gracza na arenę Radahna i odtwarzała przerywnik.
- Ognisty Olbrzym ma dwie flagi zabicia, 1252520800 i 1052520800. Decyduje
  pierwsza.
- Patches i sojusznicy Ledy są jednocześnie bossami i postaciami z zadań. Dopóki
  zadanie mówi, że nie żyją, gra przy wczytaniu ponownie oznacza bossa jako
  martwego. Wskrzeszenie czyści więc 3683 u Patchesa oraz 4399, 4419, 4439,
  4459, 4479 i 4579 u grupy Ledy, a także 4902 (ponownie włącza flagę zabicia),
  20019255 i 20019257 (bez nich Leda odzywa się przed walką).
- Śmierć Rykarda kończy zadanie Patchesa tylko wtedy, gdy postać jeszcze go nie
  spotkała (3680 razem z 3685). Na dalszym etapie Patches przeżywa.
- 61xxx to trwały zapis. Nowa podróż czyści `State` i zostawia 61xxx, dlatego nie
  bierze on udziału w poniższym sprawdzeniu.

## Stan niepełny

`BossState` uznaje bossa za martwego, gdy jest ustawiona jego flaga zabicia,
a za niepełnego, gdy inna flaga ze `State` mówi co innego. Tak wygląda zabicie
wykonane w SaveForge 1.9.0 lub starszym. Zakładka oznacza takiego bossa jako
„Incomplete”, a naprawia go zarówno Kill, jak i Respawn.

Flaga 1xxx żywego bossa nie oznacza stanu niepełnego. Po wskrzeszeniu gra ustawia
ją ponownie przy wczytaniu, bo zapis 61xxx nadal istnieje.

## Zapis

`SetBossesDefeated` najpierw sprawdza wszystkie flagi wszystkich bossów. Błędne ID
albo flaga spoza zapisu odrzuca całe żądanie. Akcja zbiorcza to jeden krok
cofania. Presety używają tego samego kodu, więc stary preset z ID 9xxx też zabija
bossów w pełni.

## Skąd pochodzą flagi

Wszystkie 211 walk przeprowadzono w Elden Ring 1.17.2 w trybie offline. Flagi
zdarzeń porównano przed zabiciem, po nim i po ponownym wczytaniu obszaru, a po
wczytaniu bossa nie mogło już być. Wyniki porównano z 52 postaciami
z istniejących zapisów (607 martwych bossów, żadnego stanu niepełnego).

- Dla 22 bossów flaga 1xxx pochodzi tylko z zapisów.
- Hrabia Ymir zginął jako ukryta postać. Zwykła walka może ustawiać więcej flag.
- 88 flag z listy er-save-manager nie ustawiło żadne zmierzone zabicie. SaveForge
  ich nie zapisuje.

Te flagi zmieniają się podczas zabicia i zostały celowo pominięte:

- okna samouczka (17xx, 69xxx, od 7105xx do 7109xx)
- pora dnia i przerywniki (55x, 57x, 98xx, 2200)
- flagi map z zakresów 2000, 3000 i 5000, które gra odbudowuje lub czyści
