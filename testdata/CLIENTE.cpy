      ******************************************************************
      * CLIENTE - MAESTRO DE CLIENTES                                  *
      * LRECL=143                                                      *
      ******************************************************************
       01  REG-CLIENTE.
           05 CLI-NUMERO          PIC 9(10).
           05 CLI-NOMBRE          PIC X(30).
           05 CLI-SALDO           PIC S9(11)V99 COMP-3.
           05 CLI-FECHA-ALTA.
              10 CLI-ANIO         PIC 9(4).
              10 CLI-MES          PIC 9(2).
              10 CLI-DIA          PIC 9(2).
           05 CLI-FECHA-NUM REDEFINES CLI-FECHA-ALTA
                                  PIC 9(8).
           05 CLI-CANT-CUENTAS    PIC S9(4) COMP.
           05 CLI-CUENTAS OCCURS 5 TIMES.
              10 CTA-NUMERO       PIC X(12).
              10 CTA-TIPO         PIC X.
                 88 CTA-CAJA-AHORRO     VALUE 'A'.
                 88 CTA-CUENTA-CORRIENTE VALUE 'C'.
           05 CLI-IMPORTE-ED      PIC ZZZ,ZZ9.99-.
           05 FILLER              PIC X(10).
