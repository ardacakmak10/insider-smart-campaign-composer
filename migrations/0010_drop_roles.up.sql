-- Tek hesap, rol yok (D79): yetki yalnizca sahipliktir. Rol kolonu ve kisiti kalkar.
ALTER TABLE users DROP COLUMN roles;
